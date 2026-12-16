package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestReferencePlans(t *testing.T) {
	checkPlans(t, "results", reports, false)
	checkPlans(t, "gist", []string{"performance"}, true)
}

func checkPlans(t *testing.T, folder string, reports []string, gist bool) {
	dir := filepath.Join("..", "..", "bench", folder)
	f, err := os.Open(filepath.Join(dir, "samples.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	for _, name := range reports {
		for _, phase := range []string{"before", "after"} {
			var m measurement
			for _, row := range rows[1:] {
				if row[0] != phase || row[1] != name {
					continue
				}
				ms, err := strconv.ParseFloat(row[3], 64)
				if err != nil {
					t.Fatal(err)
				}
				m.samples = append(m.samples, sample{ms: ms})
			}
			file := name + "-" + phase + ".txt"
			raw, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				t.Fatal(err)
			}
			s, err := parsePlan(string(raw))
			if err != nil || len(m.samples) != 9 || s.ms != m.median().ms || s.hit+s.read == 0 {
				t.Fatalf("invalid median plan %s: %v", file, err)
			}
			if err = os.WriteFile(filepath.Join(out, file), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = render(out, gist); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(out, "plans.html"))
	if err != nil || strings.Count(string(html), "<pre>") != 2*len(reports) {
		t.Fatalf("incomplete comparison: %v", err)
	}
}

func TestIncompletePlan(t *testing.T) {
	if _, err := parsePlan("  Buffers: shared hit=1\nPlanning Time: 0.1 ms\n"); err == nil {
		t.Fatal("missing execution time")
	}
}
