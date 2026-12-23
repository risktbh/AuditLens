package main

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Sheets map[string][][]string

var inputs = []string{"Receipts", "Invoices", "Vendors", "Events"}
var schema = Sheets{
	"Receipts": {{"PO Number", "Receipt ID", "Received Qty"}},
	"Invoices": {{"PO Number", "Invoice", "Billed Qty", "Unit Price"}},
	"Vendors":  {{"Vendor", "Bank Code", "Account", "Tax ID"}},
	"Events":   {{"PO Number", "Activity", "Timestamp", "User"}},
}
var steps = []string{"Create PO", "Approve PO", "Receive goods", "Enter invoice", "Release payment"}

const layout = "2006-01-02 15:04:05"

func sampleControls(rows []Row) Sheets {
	s := Sheets{}
	vendors := map[string]bool{}
	for i, r := range rows {
		id := strconv.Itoa(10000 + i)
		if !vendors[r.Vendor] {
			account, tax := "0800"+id, "TAX"+id
			if len(vendors) == 3 {
				account = "080010000"
			}
			if len(vendors) == 6 {
				tax = "TAX10001"
			}
			vendors[r.Vendor] = true
			s["Vendors"] = append(s["Vendors"], []string{r.Vendor, "BANK01", account, tax})
		}
		qty, price := r.Qty, r.Price
		if i%23 == 0 && qty > 1 {
			qty--
		}
		if i%39 == 0 {
			price += 45000
		}
		if i%57 != 0 {
			s["Receipts"] = append(s["Receipts"], []string{r.PO, "GR-" + id, fmt.Sprint(qty)})
		}
		s["Invoices"] = append(s["Invoices"], []string{r.PO, r.Invoice, fmt.Sprint(r.Qty), fmt.Sprint(price)})
		date, _ := time.Parse(time.DateOnly, r.Date)
		actors := []string{"Ayu", "Bayu", "Citra", "Dian", "Eka"}
		if i%29 == 0 {
			actors[1] = actors[0]
		}
		if i%37 == 0 {
			actors[4] = actors[3]
		}
		for j, step := range steps {
			if j == 1 && i%41 == 0 || j == 2 && i%57 == 0 {
				continue
			}
			h := []int{8, 10, 32 + i%40, 80, 102 + i%48}[j]
			if j == 3 && i%31 == 0 {
				h = 20
			}
			event := []string{r.PO, step, date.Add(time.Duration(h) * time.Hour).Format(layout), actors[j]}
			s["Events"] = append(s["Events"], event)
			if j == 1 && i%53 == 0 {
				s["Events"] = append(s["Events"], []string{r.PO, step, date.Add(11 * time.Hour).Format(layout), actors[j]})
			}
		}
	}
	return s
}
func loadControls(file io.ReadSeeker) (Sheets, error) {
	if _, err := file.Seek(0, 0); err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(file, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 32 << 20, RawCellValue: true})
	if err != nil {
		return nil, err
	}
	defer f.Close()
	props, err := f.GetWorkbookProps()
	if err != nil {
		return nil, err
	}
	s := Sheets{}
	for _, name := range inputs {
		idx, _ := f.GetSheetIndex(name)
		if idx < 1 {
			continue
		}
		it, e := f.Rows(name)
		if e != nil {
			return nil, e
		}
		defer it.Close()
		cols := schema[name][0]
		s[name] = [][]string{}
		for i := 1; it.Next(); i++ {
			if i > 100001 {
				return nil, fmt.Errorf("%s exceeds 100,000 rows", name)
			}
			row, e := it.Columns(excelize.Options{RawCellValue: true})
			if e != nil {
				return nil, e
			}
			if i > 1 && len(row) == 0 {
				continue
			}
			if len(row) < len(cols) {
				return nil, fmt.Errorf("%s row %d needs %s", name, i, strings.Join(cols, ", "))
			}
			for j, col := range cols {
				row[j] = strings.TrimSpace(row[j])
				if row[j] == "" || len(row[j]) > 160 || i == 1 && key(row[j]) != key(col) {
					return nil, fmt.Errorf("%s row %d invalid %s", name, i, col)
				}
			}
			if i == 1 {
				continue
			}
			if name == "Events" {
				if num, x := strconv.ParseFloat(row[2], 64); x == nil && num >= 1 && num < 2958466 {
					dt, x := excelize.ExcelDateToTime(num, props.Date1904 != nil && *props.Date1904)
					if x != nil {
						return nil, x
					}
					row[2] = dt.Format(layout)
				}
			}
			s[name] = append(s[name], row[:len(cols)])
		}
		if it.Error() != nil {
			return nil, it.Error()
		}
	}
	return s, nil
}

type Check struct {
	ID, Subject, Status, Reason string
	Values                      []string
	Detail                      []string
}
type Module struct {
	Note          string
	Name, Missing string
	Columns       []string
	Checks        []Check
	Edges         [][]string
}

func (m *Module) record(c Check) {
	if c.Status == "" {
		c.Status = "Clear"
		c.Reason = "No exception detected"
	}
	m.Checks = append(m.Checks, c)
}
func (m *Module) issue(c *Check, status, why string) {
	if c.Status == "" || status == "High" {
		c.Status = status
	}
	if c.Reason != "" {
		c.Reason += " · "
	}
	c.Reason += why
}
func controls(rows []Row, s Sheets, tol int) ([]Module, error) {
	mods := []Module{
		{Name: "Three-way matching", Columns: []string{"Ordered", "Received", "Billed", "Exposure (IDR)"}},
		{Name: "Segregation of duties", Columns: []string{"Users", "Events"}},
		{Name: "Vendor risk", Columns: []string{"Orders", "Spend (IDR)"}},
		{Name: "Process mining", Columns: []string{"Steps", "Elapsed (h)"}},
	}
	orders := map[string]Row{}
	byVendor := map[string][]Row{}
	for _, r := range rows {
		orders[key(r.PO)] = r
		byVendor[key(r.Vendor)] = append(byVendor[key(r.Vendor)], r)
	}
	for _, name := range []string{"Receipts", "Invoices", "Events"} {
		for _, v := range s[name] {
			if _, ok := orders[key(v[0])]; !ok {
				return nil, fmt.Errorf("%s references unknown PO %s", name, v[0])
			}
		}
	}
	if s["Invoices"] == nil || s["Receipts"] == nil {
		mods[0].Missing = "Add Receipts and Invoices sheets to compare documents."
	} else if e := matching(&mods[0], rows, s, tol); e != nil {
		return nil, e
	}
	if s["Vendors"] == nil {
		mods[2].Missing = "Add the Vendors sheet to compare bank and tax records."
	} else if e := vendors(&mods[2], byVendor, s); e != nil {
		return nil, e
	}
	if len(s["Events"]) == 0 {
		mods[1].Missing = "Add activity records in Events to check user conflicts."
		mods[3].Missing = "Add activity records in Events to reconstruct process paths."
	} else if e := process(&mods[1], &mods[3], rows, s); e != nil {
		return nil, e
	}
	for i := range mods {
		rank := map[string]int{"High": 0, "Review": 1, "Incomplete": 2, "Clear": 3}
		a := mods[i].Checks
		sort.SliceStable(a, func(i, j int) bool { return rank[a[i].Status] < rank[a[j].Status] })
	}
	return mods, nil
}
func matching(m *Module, rows []Row, s Sheets, tol int) error {
	gr := map[string]int{}
	ids := map[string][]string{}
	seen := map[[2]string]bool{}
	for _, v := range s["Receipts"] {
		k := key(v[0])
		id := [2]string{k, key(v[1])}
		n, e := strconv.Atoi(v[2])
		if seen[id] || e != nil || n < 1 || n > 100000000 {
			return fmt.Errorf("Invalid or repeated receipt %s for %s", v[1], v[0])
		}
		seen[id] = true
		gr[k] += n
		ids[k] = append(ids[k], v[1])
	}
	bills := map[string][]string{}
	for _, v := range s["Invoices"] {
		k := key(v[0])
		if bills[k] != nil {
			return fmt.Errorf("Only one invoice per PO supported (%s)", v[0])
		}
		bills[k] = v
	}
	for _, r := range rows {
		k := key(r.PO)
		g := gr[k]
		v := bills[k]
		c := Check{ID: r.PO, Subject: r.Vendor, Values: []string{fmt.Sprint(r.Qty), fmt.Sprint(g), "—", "—"}, Detail: []string{fmt.Sprintf("%s · PO unit price Rp %d · Price tolerance %d%%", r.Material, r.Price, tol), "Receipts: " + strings.Join(ids[k], ", ")}}
		if g > r.Qty {
			m.issue(&c, "Review", "Excess receipt")
		}
		if v == nil {
			m.issue(&c, "Incomplete", "Invoice missing")
			m.record(c)
			continue
		}
		q, e := strconv.Atoi(v[2])
		p, x := strconv.Atoi(v[3])
		if e != nil || x != nil || q < 1 || q > 100000000 || p < 1 || p > 900000000000/q {
			return fmt.Errorf("Invalid invoice quantity or price for %s", r.PO)
		}
		if key(v[1]) != key(r.Invoice) {
			m.issue(&c, "Review", "Invoice reference mismatch")
		}
		if g == 0 {
			m.issue(&c, "High", "Missing receipt")
		} else if q > g {
			m.issue(&c, "High", "Billed above receipt")
		}
		if q > r.Qty {
			m.issue(&c, "High", "Billed above PO")
		}
		if p*100 > r.Price*(100+tol) {
			m.issue(&c, "High", "Price above tolerance")
		} else if p*100 < r.Price*(100-tol) {
			m.issue(&c, "Review", "Price below tolerance")
		}
		if q < min(g, r.Qty) {
			m.issue(&c, "Review", "Partial billing")
		}
		if g < r.Qty && g > 0 && q <= g {
			m.issue(&c, "Review", "Partial delivery")
		}
		// Separate excess units from price variance to avoid counting the same units twice.
		covered := min(q, g, r.Qty)
		extra := (q - covered) * p
		if p*100 > r.Price*(100+tol) {
			extra += covered * (p - r.Price)
		}
		c.Values[2] = v[2]
		c.Values[3] = fmt.Sprint(extra)
		c.Detail = append(c.Detail, fmt.Sprintf("Expected %s · Actual %s · %d units at Rp %d", r.Invoice, v[1], q, p), fmt.Sprintf("%d unsupported units · %d supported units · Potential exposure Rp %d", q-covered, covered, extra))
		m.record(c)
	}
	return nil
}
func clean(v string) string {
	return strings.NewReplacer(" ", "", "-", "", ".", "", "/", "").Replace(key(v))
}
func vendors(m *Module, groups map[string][]Row, s Sheets) error {
	bank, tax := map[string][]string{}, map[string][]string{}
	master := map[string][]string{}
	for _, v := range s["Vendors"] {
		k := key(v[0])
		if master[k] != nil || clean(v[1]) == "" || clean(v[2]) == "" || clean(v[3]) == "" {
			return fmt.Errorf("Invalid or duplicate vendor %s", v[0])
		}
		master[k] = v
		b := clean(v[1]) + "|" + clean(v[2])
		bank[b] = append(bank[b], v[0])
		tax[clean(v[3])] = append(tax[clean(v[3])], v[0])
		if groups[k] == nil {
			groups[k] = []Row{}
		}
	}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		orders := groups[k]
		sum := 0
		for _, r := range orders {
			sum += r.Amount
		}
		c := Check{ID: "Vendor", Values: []string{fmt.Sprint(len(orders)), fmt.Sprint(sum)}}
		v := master[k]
		if v == nil {
			c.Subject = orders[0].Vendor
			m.issue(&c, "Incomplete", "No master record")
		} else {
			c.Subject = v[0]
			for i, peers := range [][]string{bank[clean(v[1])+"|"+clean(v[2])], tax[clean(v[3])]} {
				if len(peers) < 2 {
					continue
				}
				rule := []string{"Shared bank account", "Shared tax ID"}[i]
				m.issue(&c, "High", rule)
				c.Detail = append(c.Detail, fmt.Sprintf("%s · %d vendors · %s", rule, len(peers), strings.Join(peers[:min(8, len(peers))], ", ")))
			}
		}
		m.record(c)
	}
	return nil
}
