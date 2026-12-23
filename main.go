package main

import (
	"net"
	"os/exec"
	"runtime"

	"embed"
	"encoding/json"
	"fmt"
	"github.com/xuri/excelize/v2"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed web
var assets embed.FS
var header = []string{"PO Number", "Date", "Vendor", "Material", "Qty", "Unit Price", "Invoice"}

func read(src io.Reader) ([]Row, error) {
	f, e := excelize.OpenReader(src, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 32 << 20, RawCellValue: true})
	if e != nil {
		return nil, fmt.Errorf("Cannot open workbook. Use an unencrypted .xlsx file.")
	}
	defer f.Close()
	sheet := f.GetSheetName(0)
	it, e := f.Rows(sheet)
	if e != nil {
		return nil, e
	}
	defer it.Close()
	props, e := f.GetWorkbookProps()
	if e != nil {
		return nil, e
	}
	seen := map[string]bool{}
	var rows []Row
	for i := 1; it.Next(); i++ {
		if i > 10001 {
			return nil, fmt.Errorf("Maximum 10,000 data rows.")
		}
		v, e := it.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return nil, e
		}
		for j := range v {
			v[j] = strings.TrimSpace(v[j])
			if len(v[j]) > 160 {
				return nil, fmt.Errorf("Row %d contains a field longer than 160 bytes.", i)
			}
		}
		if i == 1 {
			if len(v) < 7 || key(strings.Join(v[:7], "|")) != key(strings.Join(header, "|")) {
				return nil, fmt.Errorf("Use the template headers in order. Expected %s.", strings.Join(header, ", "))
			}
			continue
		}
		if strings.Join(v, "") == "" {
			continue
		}
		if len(v) < 7 {
			return nil, fmt.Errorf("Row %d needs all seven columns.", i)
		}
		for j, s := range v[:7] {
			if s == "" {
				return nil, fmt.Errorf("Row %d is missing %s.", i, header[j])
			}
		}
		if seen[key(v[0])] {
			return nil, fmt.Errorf("Row %d repeats a PO number. Use one row per order.", i)
		}
		seen[key(v[0])] = true
		date, err := time.Parse(time.DateOnly, v[1])
		if err != nil {
			serial, x := strconv.ParseFloat(v[1], 64)
			if x != nil || !(serial >= 1 && serial < 2958466) {
				return nil, fmt.Errorf("Row %d needs an Excel date or YYYY-MM-DD.", i)
			}
			date, err = excelize.ExcelDateToTime(serial, props.Date1904 != nil && *props.Date1904)
			if err != nil {
				return nil, err
			}
		}
		q, a := strconv.Atoi(v[4])
		p, b := strconv.Atoi(v[5])
		if a != nil || b != nil || q < 1 || p < 1 || q > 100000000 || p > 900000000000/q {
			return nil, fmt.Errorf("Row %d needs positive whole quantities and prices with a total up to Rp 900 billion.", i)
		}
		rows = append(rows, Row{PO: v[0], Date: date.Format(time.DateOnly), Vendor: v[2], Material: v[3], Qty: q, Price: p, Invoice: v[6]})
	}
	if it.Error() != nil {
		return nil, it.Error()
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("The first sheet has no transactions.")
	}
	return rows, nil
}
func workbook(rows []Row, report bool, mods ...Module) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	s := "Sheet1"
	h := append([]string{}, header...)
	if report {
		h = append(h, "Amount", "Risk", "Rules", "Evidence")
	}
	f.SetSheetRow(s, "A1", &h)
	style, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"10695D"}}})
	f.SetCellStyle(s, "A1", "K1", style)
	f.SetColWidth(s, "A", "K", 19)
	f.SetColWidth(s, "C", "D", 32)
	if report {
		f.SetColWidth(s, "J", "J", 42)
		f.SetColWidth(s, "K", "K", 95)
	}
	line := 2
	for _, r := range rows {
		v := []any{r.PO, r.Date, r.Vendor, r.Material, r.Qty, r.Price, r.Invoice}
		if report {
			if r.Risk == "" {
				continue
			}
			var labels, reasons []string
			for _, f := range r.Flags {
				labels = append(labels, f.Rule)
				reasons = append(reasons, f.Reason)
			}
			v = append(v, r.Amount, r.Risk, strings.Join(labels, ", "), strings.Join(reasons, " | "))
		}
		if e := f.SetSheetRow(s, fmt.Sprint("A", line), &v); e != nil {
			return nil, e
		}
		line++
	}
	if err := extraSheets(f, rows, report, mods); err != nil {
		return nil, err
	}
	buf, e := f.WriteToBuffer()
	if e != nil {
		return nil, e
	}
	return buf.Bytes(), nil
}
func api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	if r.Method == "GET" {
		data, e := workbook(demo(), false)
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		w.Write(data)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	if r.ParseMultipartForm(10<<20) != nil {
		http.Error(w, "Invalid form or upload exceeds 10 MB.", 400)
		return
	}
	var c Config
	if json.Unmarshal([]byte(r.FormValue("config")), &c) != nil || c.Limit < 1 || c.Limit > 900000000000 || c.Days < 1 || c.Days > 365 || c.Deviation < 0 || c.Deviation > 1000 {
		http.Error(w, "Invalid rule settings.", 400)
		return
	}
	rows := demo()
	var sheets Sheets
	if r.FormValue("demo") != "true" {
		file, _, e := r.FormFile("file")
		if e != nil {
			http.Error(w, "Choose an Excel file.", 400)
			return
		}
		defer file.Close()
		rows, e = read(file)
		if e == nil {
			sheets, e = loadControls(file)
		}
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
	}
	scan(rows, c)
	if r.FormValue("demo") == "true" {
		sheets = sampleControls(rows)
	}
	tol := 0
	if raw := r.FormValue("tolerance"); raw != "" {
		var err error
		tol, err = strconv.Atoi(raw)
		if err != nil || tol < 0 || tol > 100 {
			http.Error(w, "Invalid tolerance", 400)
			return
		}
	}
	mods, err := controls(rows, sheets, tol)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if r.URL.Path == "/api/report" || r.URL.Query().Get("controls") == "1" {
		mods = append(mods, benford(rows), anomalies(rows))
	}
	if r.URL.Path == "/api/report" {
		data, e := workbook(rows, true, mods...)
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		w.Write(data)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Query().Get("controls") == "1" {
		json.NewEncoder(w).Encode(map[string]any{"rows": rows, "modules": mods})
		return
	}
	json.NewEncoder(w).Encode(rows)
}
func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sample.xlsx", api)
	mux.HandleFunc("POST /api/scan", api)
	mux.HandleFunc("POST /api/report", api)
	web, _ := fs.Sub(assets, "web")
	mux.Handle("/", http.FileServerFS(web))
	addr := os.Getenv("AUDIT_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	log.Print("AuditLens http://" + addr)
	server := http.Server{Addr: addr, Handler: http.NewCrossOriginProtection().Handler(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	ln, err := net.Listen("tcp", addr)
	desktop := runtime.GOOS == "windows" && os.Getenv("AUDIT_ADDR") == "" && os.Getenv("AUDIT_NO_BROWSER") != "1"
	if err != nil {
		if desktop && alreadyRunning() {
			openDashboard()
			return
		}
		log.Fatal(err)
	}
	if desktop {
		fmt.Println("Keep this window open while using AuditLens. Press Ctrl+C to stop.")
		openDashboard()
	}
	log.Fatal(server.Serve(ln))
}

const dashboard = "http://127.0.0.1:8787/"

func alreadyRunning() bool {
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(dashboard)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return err == nil && resp.StatusCode == 200 && strings.Contains(string(data), "<title>AuditLens")
}

func openDashboard() {
	if err := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", dashboard).Start(); err != nil {
		log.Printf("Open %s manually (%v)", dashboard, err)
	}
}
