package main

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"testing"
)

func TestControls(t *testing.T) {
	rows := []Row{{PO: "P1", Qty: 10, Price: 100, Vendor: "X", Invoice: "I1", Amount: 1000}}
	s := Sheets{"Receipts": {{"P1", "G1", "5"}, {"P1", "G2", "3"}}, "Invoices": {{"P1", "I1", "10", "110"}}, "Vendors": {{"X", "AB", "01-02", "A"}, {"Y", "AB", "0102", "B"}, {"Z", "CD", "0102", "C"}}, "Events": {
		{"P1", "Release payment", "2026-01-01 11:00:00", "B"},
		{"P1", "Create PO", "2026-01-01 08:00:00", "A"},
		{"P1", "Approve PO", "2026-01-01 09:00:00", "a"},
	}}
	m, e := controls(rows, s, 0)
	if e != nil {
		t.Fatal(e)
	}
	if m[0].Checks[0].Values[3] != "300" {
		t.Fatal(m[0])
	}
	if m[1].Checks[0].Status != "High" || m[2].Checks[0].Status != "High" || m[2].Checks[2].Status != "Clear" {
		t.Fatal(m)
	}
	if m[3].Checks[0].Status != "High" || m[3].Edges[0][3] != "1.0" || m[3].Checks[0].Values[1] != "3.0" {
		t.Fatal(m[3])
	}
	m, e = controls(rows, s, 10)
	if e != nil || m[0].Checks[0].Values[3] != "220" {
		t.Fatal(e, m)
	}
	s["Receipts"] = append(s["Receipts"], []string{"P1", "G3", "2"})
	m, e = controls(rows, s, 10)
	if e != nil || m[0].Checks[0].Status != "Clear" {
		t.Fatal(e, m)
	}
	s["Receipts"][2][1] = "G2"
	if _, err := controls(rows, s, 0); err == nil {
		t.Fatal("duplicate receipt counted")
	}
	m, e = controls(rows, nil, 0)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range m {
		if x.Missing == "" {
			t.Fatal(x.Name)
		}
	}
}
func TestControlWorkbook(t *testing.T) {
	rows := demo()
	scan(rows, cfg)
	b, e := workbook(rows, false)
	if e != nil {
		t.Fatal(e)
	}
	s, e := loadControls(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	m, e := controls(rows, s, 0)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range m {
		if len(x.Checks) == 0 || x.Checks[0].Status != "High" || x.Checks[len(x.Checks)-1].Status != "Clear" {
			t.Fatal(x.Name)
		}
	}
	b, e = workbook(rows, true, m...)
	if e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenReader(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if len(f.GetSheetList()) != 6 {
		t.Fatal(f.GetSheetList())
	}
	for _, x := range m {
		data, e := f.GetRows(x.Name)
		if e != nil || len(data) != len(x.Checks)+1 {
			t.Fatal(x.Name, e)
		}
	}
}
