package main

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"sort"
	"strings"
	"time"
)

type event struct {
	step int
	at   time.Time
	user string
}
type edge struct {
	count int
	hours float64
}

func process(sod, flow *Module, rows []Row, s Sheets) error {
	logs := map[string][]event{}
	for _, v := range s["Events"] {
		j := -1
		for i, step := range steps {
			if key(step) == key(v[1]) {
				j = i
			}
		}
		at, e := time.Parse(layout, v[2])
		if e != nil || j < 0 {
			return fmt.Errorf("Events %s requires YYYY-MM-DD HH:MM:SS and an activity from %s", v[0], strings.Join(steps, ", "))
		}
		k := key(v[0])
		logs[k] = append(logs[k], event{j, at, v[3]})
		if len(logs[k]) > 100 {
			return fmt.Errorf("Maximum 100 events per PO (%s)", v[0])
		}
	}
	edges := map[[2]int]edge{}
	for _, r := range rows {
		list := logs[key(r.PO)]
		sort.SliceStable(list, func(i, j int) bool { return list[i].at.Before(list[j].at) })
		a := Check{ID: r.PO, Subject: r.Vendor}
		b := a
		users := map[string]int{}
		var seen [5]bool
		elapsed := "—"
		if len(list) == 0 {
			flow.issue(&b, "Incomplete", "No events")
		} else {
			elapsed = fmt.Sprintf("%.1f", list[len(list)-1].at.Sub(list[0].at).Hours())
		}
		for i, e := range list {
			step := steps[e.step]
			user := key(e.user)
			b.Detail = append(b.Detail, e.at.Format(layout)+" · "+step+" · "+e.user)
			users[user] |= 1 << e.step
			if seen[e.step] && !strings.Contains(b.Reason, "Repeated activity") {
				flow.issue(&b, "Review", "Repeated activity")
			}
			if e.step >= 2 && !seen[1] && !strings.Contains(b.Reason, "Approval bypass") {
				flow.issue(&b, "High", "Approval bypass")
			}
			if e.step == 3 && !seen[2] && !seen[3] {
				flow.issue(&b, "Review", "Invoice before receipt")
			}
			if e.step == 4 && (!seen[2] || !seen[3]) && !seen[4] {
				flow.issue(&b, "High", "Premature payment")
			}
			if i > 0 {
				prev := list[i-1]
				k := [2]int{prev.step, e.step}
				t := edges[k]
				t.count++
				t.hours += e.at.Sub(prev.at).Hours()
				edges[k] = t
				if e.step < prev.step && !strings.Contains(b.Reason, "Reversed sequence") {
					flow.issue(&b, "Review", "Reversed sequence")
				}
			}
			seen[e.step] = true
		}
		a.Detail = append(a.Detail, b.Detail...)
		for _, pair := range [][2]int{{0, 1}, {2, 3}, {3, 4}, {0, 4}} {
			var conflicts []string
			mask := 1<<pair[0] | 1<<pair[1]
			for u, bits := range users {
				if bits&mask == mask {
					conflicts = append(conflicts, u)
				}
			}
			if len(conflicts) > 0 {
				sort.Strings(conflicts)
				sod.issue(&a, "High", steps[pair[0]]+" + "+steps[pair[1]]+" ("+strings.Join(conflicts, ", ")+")")
			}
		}
		for i, ok := range seen {
			if !ok {
				if len(list) > 0 {
					flow.issue(&b, "Incomplete", "Missing "+steps[i])
				}
				if a.Status == "" {
					sod.issue(&a, "Incomplete", "Partial activity log")
				}
			}
		}
		a.Values = []string{fmt.Sprint(len(users)), fmt.Sprint(len(list))}
		b.Values = []string{fmt.Sprint(len(list)), elapsed}
		sod.record(a)
		flow.record(b)
	}
	for i, from := range steps {
		for j, to := range steps {
			t := edges[[2]int{i, j}]
			if t.count > 0 {
				flow.Edges = append(flow.Edges, []string{from, to, fmt.Sprint(t.count), fmt.Sprintf("%.1f", t.hours/float64(t.count))})
			}
		}
	}
	return nil
}
func addSheet(f *excelize.File, name string, cols []string, data [][]string) error {
	if _, e := f.NewSheet(name); e != nil {
		return e
	}
	style, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"10695D"}}})
	if e != nil {
		return e
	}
	f.SetColWidth(name, "A", "K", 24)
	f.SetColWidth(name, "C", "C", 32)
	f.SetColWidth(name, "D", "D", 42)
	f.SetCellStyle(name, "A1", "K1", style)
	if e = f.SetSheetRow(name, "A1", &cols); e != nil {
		return e
	}
	for i, v := range data {
		if e = f.SetSheetRow(name, fmt.Sprint("A", i+2), &v); e != nil {
			return e
		}
	}
	return nil
}
func extraSheets(f *excelize.File, rows []Row, report bool, mods []Module) error {
	if !report {
		s := sampleControls(rows)
		for _, n := range inputs {
			if e := addSheet(f, n, schema[n][0], s[n]); e != nil {
				return e
			}
		}
	}
	for _, m := range mods {
		var data [][]string
		if m.Name == "Benford" && m.Missing == "" {
			for _, c := range m.Checks {
				data = append(data, append([]string{c.ID}, c.Values...))
			}
			if err := addSheet(f, m.Name, append([]string{"Leading digit"}, m.Columns...), data); err != nil {
				return err
			}
			if err := f.SetCellStr(m.Name, "A12", m.Note); err != nil {
				return err
			}
			continue
		}
		for _, c := range m.Checks {
			v := append([]string{c.ID, c.Subject, c.Status, c.Reason}, c.Values...)
			data = append(data, append(v, strings.Join(c.Detail, " | ")))
		}
		if m.Missing != "" {
			data = append(data, []string{"", "", "Unavailable", m.Missing})
		}
		cols := append([]string{"Reference", "Vendor", "Status", "Result"}, m.Columns...)
		if e := addSheet(f, m.Name, append(cols, "Evidence"), data); e != nil {
			return e
		}
		if m.Note != "" {
			if err := f.SetCellStr(m.Name, fmt.Sprint("A", len(data)+3), m.Note); err != nil {
				return err
			}
		}
		if len(m.Edges) > 0 {
			if e := addSheet(f, "Transitions", []string{"From", "To", "Frequency", "Mean hours"}, m.Edges); e != nil {
				return e
			}
		}
	}
	return nil
}
