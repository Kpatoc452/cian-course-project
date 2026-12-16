package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"cian/internal/postgres"

	"github.com/jackc/pgx/v5"
)

const explain = "EXPLAIN (ANALYZE, BUFFERS, WAL, SETTINGS, FORMAT TEXT) "
const prepareContracts = `INSERT INTO applications(id,listing_id,tenant_id,start_date,end_date,rate_kopecks,status,created_at)
 OVERRIDING SYSTEM VALUE
 SELECT -id,id,201+id,date '2027-06-01',date '2027-06-08',rate_kopecks,'ACCEPTED',timestamptz '2027-05-01 10:00+03'
 FROM listings ORDER BY id LIMIT 500`

type sample struct {
	run                   int
	ms, planning          float64
	hit, read, dirty, wal int
	plan                  string
}
type measurement struct {
	phase, name, hash string
	samples           []sample
}

func (m measurement) median() sample {
	ordered := append([]sample(nil), m.samples...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ms < ordered[j].ms })
	return ordered[len(ordered)/2]
}

func measure(ctx context.Context, db *pgx.Conn, phase, name string, baseline bool) (measurement, error) {
	m := measurement{phase: phase, name: name}
	writing := strings.HasPrefix(name, "insert_")
	var sql string
	if writing {
		data, err := os.ReadFile(filepath.Join("bench", name+".sql"))
		if err != nil {
			return m, err
		}
		sql = strings.TrimSuffix(strings.TrimSpace(string(data)), ";")
	} else {
		var err error
		sql, err = postgres.AnalyticsSQL(name)
		if err != nil {
			return m, err
		}
	}
	if baseline {
		const predicate = "daterange(start_date, end_date, '[)') && daterange($2::text::date, $3::text::date, '[)')"
		if strings.Count(sql, predicate) != 1 {
			return m, fmt.Errorf("Q8 range predicate changed")
		}
		sql = strings.Replace(sql, predicate, "start_date < $3::text::date AND end_date > $2::text::date", 1)
	}
	var args []any
	if !writing {
		args = []any{reportOwner, from, to, pageSize, 0}
		// Compare every page, including rows after the measured LIMIT.
		var hash string
		check := strings.TrimSuffix(sql, "LIMIT $4 OFFSET $5")
		if check == sql {
			return m, fmt.Errorf("report pagination changed")
		}
		err := db.QueryRow(ctx, "SELECT json_agg(r)::text FROM ("+check+") r", args[:3]...).Scan(&hash)
		if err != nil {
			return m, err
		}
		m.hash = fmt.Sprintf("%x", sha256.Sum256([]byte(hash)))
	}
	for run := 1 - warmups; run <= repetitions; run++ {
		s, err := probe(ctx, db, name, sql, args)
		if err != nil {
			return m, err
		}
		if run > 0 {
			s.run = run
			m.samples = append(m.samples, s)
		}
	}
	return m, nil
}

func probe(ctx context.Context, db *pgx.Conn, name, sql string, args []any) (sample, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return sample{}, err
	}
	defer tx.Rollback(ctx)
	if name == "insert_contracts" {
		if _, err = tx.Exec(ctx, prepareContracts); err != nil {
			return sample{}, err
		}
	}
	rows, err := tx.Query(ctx, explain+sql, args...)
	if err != nil {
		return sample{}, err
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return sample{}, err
	}
	if len(args) == 0 {
		table := "applications"
		if name == "insert_contracts" {
			table = "contracts"
		}
		var inserted int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE start_date=date '2027-06-01'").Scan(&inserted); err != nil {
			return sample{}, err
		}
		if inserted != 500 {
			return sample{}, fmt.Errorf("expected 500 inserted rows, got %d", inserted)
		}
	}
	return parsePlan(strings.Join(lines, "\n") + "\n")
}

var timings = regexp.MustCompile(`(?m)^(Planning|Execution) Time: ([0-9.]+) ms`)
var buffers = regexp.MustCompile(`(?m)^  Buffers: shared ([^\n]+)`)
var counters = regexp.MustCompile(`(hit|read|dirtied)=([0-9]+)`)
var walBytes = regexp.MustCompile(`(?m)^  WAL: .*bytes=([0-9]+)`)

func parsePlan(plan string) (sample, error) {
	s := sample{plan: plan}
	times := timings.FindAllStringSubmatch(plan, -1)
	blocks := buffers.FindStringSubmatch(plan)
	if len(times) != 2 || blocks == nil {
		return s, fmt.Errorf("unexpected EXPLAIN output: %s", plan)
	}
	for _, item := range times {
		value, err := strconv.ParseFloat(item[2], 64)
		if err != nil {
			return s, err
		}
		if item[1] == "Execution" {
			s.ms = value
		} else {
			s.planning = value
		}
	}
	for _, item := range counters.FindAllStringSubmatch(blocks[1], -1) {
		value, err := strconv.Atoi(item[2])
		if err != nil {
			return s, err
		}
		switch item[1] {
		case "hit":
			s.hit = value
		case "read":
			s.read = value
		case "dirtied":
			s.dirty = value
		}
	}
	if w := walBytes.FindStringSubmatch(plan); w != nil {
		s.wal, _ = strconv.Atoi(w[1])
	}
	return s, nil
}

func save(out, info, indexes string, records []measurement) error {
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	write := func(name, value string) error { return os.WriteFile(filepath.Join(out, name), []byte(value), 0644) }
	var csv, md strings.Builder
	csv.WriteString("phase,query,run,execution_ms,planning_ms,shared_hit,shared_read,shared_dirtied,wal_bytes\n")
	fmt.Fprintf(&md, "# Планы PostgreSQL и результаты замеров\n\nВладелец %d, период [%s, %s), LIMIT %d, OFFSET 0. Прогревов на вариант — %d, измерений — %d. В таблице приведён прогон с медианой Execution Time. Время в миллисекундах. Ссылки открывают полные планы.\n\n", reportOwner, from, to, pageSize, warmups, repetitions)
	md.WriteString("| Запрос | До, мс | После, мс | До / после | Блоки hit + read до → после | WAL до → после, байт |\n|---|---:|---:|---:|---:|---:|\n")
	var hashes strings.Builder
	before := make(map[string]sample)
	for _, m := range records {
		for _, s := range m.samples {
			fmt.Fprintf(&csv, "%s,%s,%d,%.3f,%.3f,%d,%d,%d,%d\n", m.phase, m.name, s.run, s.ms, s.planning, s.hit, s.read, s.dirty, s.wal)
		}
		s := m.median()
		if err := write(m.name+"-"+m.phase+".txt", s.plan); err != nil {
			return err
		}
		if m.phase == "before" {
			before[m.name] = s
		}
		if m.phase != "before" {
			b := before[m.name]
			label := m.name
			fmt.Fprintf(&md, "| %s | [%.3f](%s-before.txt) | [%.3f](%s-%s.txt) | %.2f× | %d → %d | %d → %d |\n", label, b.ms, m.name, s.ms, m.name, m.phase, b.ms/s.ms, b.hit+b.read, s.hit+s.read, b.wal, s.wal)
			if m.hash != "" {
				fmt.Fprintf(&hashes, "%s  %s\n", m.hash, m.name)
			}
		}
	}
	md.WriteString("\n[Все замеры](samples.csv) · [Параметры PostgreSQL и число строк](environment.json)\n\n")
	if indexes == "" {
		md.WriteString("Схема 004 в обоих вариантах. Сравниваются два неравенства и пересечение диапазонов с существующим GiST contracts_no_overlap.\n\n")
	} else {
		fmt.Fprintf(&md, "Размер новых индексов после тестов записи — %s.\n\n", indexes)
	}
	fmt.Fprintf(&md, "SHA-256 полных результатов до и после совпали.\n\n```\n%s```\n", hashes.String())
	if err := write("environment.json", info+"\n"); err != nil {
		return err
	}
	if err := write("samples.csv", csv.String()); err != nil {
		return err
	}
	if err := write("README.md", md.String()); err != nil {
		return err
	}
	return render(out, indexes == "")
}
