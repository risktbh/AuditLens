package main

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"testing"
)

func TestDigitShares(t *testing.T) {
	b := benford([]Row{{Amount: 123}, {Amount: 1}, {Amount: 99}, {Amount: 80}, {Amount: 0}})
	if len(b.Checks) != 9 || b.Checks[0].Values[1] != "50.000" || b.Checks[0].Values[2] != "30.103" || b.Checks[8].Values[0] != "1" {
		t.Fatal(b)
	}
}
func TestForest(t *testing.T) {
	if anomalies(demo()[:31]).Missing == "" {
		t.Fatal("small sample")
	}
	x := make([]point, 128)
	if s := forestScores(x); s[0] < 0.49999 || s[0] > 0.50001 {
		t.Fatal(s[0])
	}
	x[64][1] = 10000
	a, b := forestScores(x), forestScores(x)
	if a[64] < 0.7 || a[64] <= a[0] || a[64] != b[64] {
		t.Fatal(a[64], a[0])
	}
}
func TestAnalyticsReport(t *testing.T) {
	rows := demo()
	scan(rows, cfg)
	mods, err := controls(rows, sampleControls(rows), 0)
	if err != nil {
		t.Fatal(err)
	}
	mods = append(mods, benford(rows), anomalies(rows))
	data, err := workbook(rows, true, mods...)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if len(f.GetSheetList()) != 8 {
		t.Fatal(f.GetSheetList())
	}
	for _, cell := range [][2]string{{"Benford", "D2"}, {"Isolation Forest", "E1001"}} {
		v, e := f.GetCellValue(cell[0], cell[1])
		if v == "" || e != nil {
			t.Fatal(cell, v, e)
		}
	}
}
