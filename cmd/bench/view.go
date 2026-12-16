package main

import (
	"bytes"
	_ "embed"
	"html/template"
	"os"
	"path/filepath"
)

//go:embed plans.html
var layout string

type panel struct {
	Title, File, Plan string
	Time              float64
	Blocks, WAL       int
}

func render(out string, gist bool) error {
	titles := map[string]string{
		"funnel": "Q2 · Воронка заявок", "demand": "Q5 · Спрос", "cancellations": "Q4 · Отмены",
		"performance": "Q8 · Рейтинг квартир", "insert_applications": "Вставка 500 заявок", "insert_contracts": "Вставка 500 договоров",
	}
	type comparison struct {
		Title  string
		Panels []panel
	}
	var data []comparison
	workloads := reports
	heading := "Планы до и после индексации"
	if gist {
		workloads = []string{"performance"}
		heading = "Q8 · Два неравенства и пересечение диапазонов GiST"
	}
	for _, name := range workloads {
		c := comparison{Title: titles[name]}
		for i, phase := range []string{"before", "after"} {
			file := name + "-" + phase + ".txt"
			raw, err := os.ReadFile(filepath.Join(out, file))
			if err != nil {
				return err
			}
			s, err := parsePlan(string(raw))
			if err != nil {
				return err
			}
			c.Panels = append(c.Panels, panel{[]string{"До", "После"}[i], file, s.plan, s.ms, s.hit + s.read, s.wal})
		}
		data = append(data, c)
	}
	t, err := template.New("plans").Parse(layout)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err = t.Execute(&buf, struct {
		Heading string
		Queries []comparison
	}{heading, data}); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "plans.html"), buf.Bytes(), 0644)
}
