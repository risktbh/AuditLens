package main

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"testing"
)

var cfg = Config{50000000, 7, 30, true}

func TestWindow(t *testing.T) {
	rows := []Row{
		{PO: "A", Vendor: "Alpha", Invoice: "1", Date: "2026-01-01", Price: 24999999, Qty: 1},
		{PO: "B", Vendor: "alpha", Invoice: "2", Date: "2026-01-07", Price: 25000001, Qty: 1},
		{PO: "C", Vendor: "Alpha", Invoice: "3", Date: "2026-01-14", Price: 25000001, Qty: 1},
		{PO: "D", Vendor: "Beta", Invoice: "3", Date: "2026-01-14", Price: 25000001, Qty: 1},
	}
	scan(rows, cfg)
	for i, r := range rows {
		if (r.Risk == "High") != (i < 2) {
			t.Fatal(r)
		}
	}
}
func TestRules(t *testing.T) {
	rows := []Row{{Date: "2026-01-03", Invoice: "X", Price: 10000000, Qty: 1}, {Date: "2026-01-05", Invoice: "x", Price: 10000000, Qty: 1}, {Date: "2026-01-06", Invoice: "Y", Price: 13000000, Qty: 1}}
	c := cfg
	c.Limit = 5000000
	scan(rows, c)
	if len(rows[0].Flags) != 3 || rows[0].Risk != "High" || rows[2].Risk != "" {
		t.Fatal(rows)
	}
	rows[2].Price++
	c.Weekend = false
	scan(rows, c)
	if len(rows[0].Flags) != 2 || rows[2].Risk != "Medium" {
		t.Fatal(rows)
	}
}
func TestExcel(t *testing.T) {
	b, e := workbook(demo(), false)
	if e != nil {
		t.Fatal(e)
	}
	rows, e := read(bytes.NewReader(b))
	if e != nil || len(rows) != 1000 {
		t.Fatal(e)
	}
	scan(rows, cfg)
	report, e := workbook(rows, true)
	if e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenReader(bytes.NewReader(report))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	data, e := f.GetRows("Sheet1")
	if e != nil || len(data) != 102 || len(data[1]) != 11 {
		t.Fatal(len(data), e)
	}
}
func TestInvalid(t *testing.T) {
	for _, src := range [][]Row{demo()[:1], demo()[:2]} {
		if len(src) == 1 {
			src[0].Qty = 0
		} else {
			src[1].PO = src[0].PO
		}
		b, e := workbook(src, false)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = read(bytes.NewReader(b)); e == nil {
			t.Fatal("invalid input accepted")
		}
	}
}
