package main

import (
	"fmt"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"math/rand"
	"sort"
	"strings"
	"time"
)

type Config struct {
	Limit, Days, Deviation int
	Weekend                bool
}
type Row struct {
	PO, Date, Vendor, Material string
	Qty, Price                 int
	Invoice                    string
	Amount                     int
	Risk                       string
	Flags                      []Flag
	day                        time.Time
}
type Flag struct{ Rule, Reason string }

var names = []string{"Duplicate invoice", "Split purchase", "Price anomaly", "Weekend transaction", "Round amount"}
var risk = []string{"High", "High", "Medium", "Low", "Low"}

func (r *Row) add(i int, reason string) {
	r.Flags = append(r.Flags, Flag{names[i], reason})
	if r.Risk == "" || risk[i] == "High" || r.Risk == "Low" {
		r.Risk = risk[i]
	}
}
func key(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
func scan(rows []Row, c Config) {
	money := message.NewPrinter(language.Indonesian)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Date < rows[j].Date })
	invoices := map[[2]string][]*Row{}
	vendors := map[string][]*Row{}
	prices := map[string][]int{}
	for i := range rows {
		r := &rows[i]
		r.Risk = ""
		r.Flags = nil
		r.Amount = r.Qty * r.Price
		r.day, _ = time.Parse(time.DateOnly, r.Date)
		v, m := key(r.Vendor), key(r.Material)
		k := [2]string{v, key(r.Invoice)}
		invoices[k] = append(invoices[k], r)
		prices[m] = append(prices[m], r.Price)
		if r.Amount < c.Limit {
			vendors[v] = append(vendors[v], r)
		}
	}
	for _, group := range invoices {
		if len(group) < 2 {
			continue
		}
		for i, r := range group {
			r.add(0, fmt.Sprintf("Invoice %s appears on %d orders for this vendor, including %s.", r.Invoice, len(group), group[(i+1)%len(group)].PO))
		}
	}
	// Mark the union of qualifying windows, visiting each matching order once.
	for _, group := range vendors {
		left, sum, next := 0, 0, 0
		for j, r := range group {
			sum += r.Amount
			for r.day.Sub(group[left].day) >= time.Duration(c.Days)*24*time.Hour {
				sum -= group[left].Amount
				left++
			}
			if sum < c.Limit {
				continue
			}
			for next = max(next, left); next <= j; next++ {
				group[next].add(1, money.Sprintf("%d orders below Rp %d for this vendor total Rp %d from %s to %s (%s through %s).", j-left+1, c.Limit, sum, group[left].Date, r.Date, group[left].PO, r.PO))
			}
		}
	}
	for _, p := range prices {
		sort.Ints(p)
	}
	for i := range rows {
		r := &rows[i]
		p := prices[key(r.Material)]
		n := len(p)
		twice := p[(n-1)/2] + p[n/2]
		if n >= 3 && r.Price*200 > twice*(100+c.Deviation) {
			r.add(2, money.Sprintf("Unit price Rp %d exceeds the material median of Rp %.1f by %.1f%% (threshold %d%%, %d orders).", r.Price, float64(twice)/2, 200*float64(r.Price)/float64(twice)-100, c.Deviation, n))
		}
		if c.Weekend && (r.day.Weekday() == 0 || r.day.Weekday() == 6) {
			r.add(3, "Order dated "+r.day.Format("Monday, 02 Jan 2006")+".")
		}
		if r.Amount%10000000 == 0 {
			r.add(4, "Order value is an exact multiple of Rp 10.000.000.")
		}
	}
}
func demo() []Row {
	rng := rand.New(rand.NewSource(92))
	rows := make([]Row, 1000)
	materials := []string{"Bearing 6205", "Steel plate", "Hydraulic oil", "Drive belt", "Ball valve", "Welding wire"}
	vendors := []string{"Aruna Teknik", "Mitra Baja", "Cakra Industri", "Nusa Logam", "Prima Mesin", "Surya Makmur", "Delta Karya", "Sentosa Abadi", "Karya Mandiri", "Sinar Jaya"}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range rows {
		d := start.AddDate(0, 0, i*181/1000)
		for d.Weekday() == 0 || d.Weekday() == 6 {
			d = d.AddDate(0, 0, 1)
		}
		if i%83 == 0 {
			d = d.AddDate(0, 0, 6-int(d.Weekday()))
		}
		m := rng.Intn(6)
		r := Row{PO: fmt.Sprintf("PO-%05d", 24001+i), Date: d.Format(time.DateOnly), Vendor: "PT " + vendors[i%10], Material: materials[m], Qty: 1 + rng.Intn(12), Price: 180000 + m*79000 + rng.Intn(37000), Invoice: fmt.Sprintf("INV-%05d", 73001+i)}
		switch i % 100 {
		case 11, 13, 17, 19:
			r.Price *= 2
		case 31:
			r.Price = 10000000
			r.Qty = 1
			r.Material = "Service package"
		case 60, 61:
			r.Vendor = "PT Mega Perkasa"
			r.Qty = 50
			r.Price = 619000
			r.Material = "Gear set"
		case 98:
			r.Invoice = rows[i-10].Invoice
		}
		rows[i] = r
	}
	return rows
}
