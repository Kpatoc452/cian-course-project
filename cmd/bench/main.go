// Command bench measures the production SQL in a new disposable PostgreSQL database.
// Run from the repository root. No application table in the source DB is touched.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	reportOwner int64 = 1
	from              = "2025-02-01"
	to                = "2025-02-08"
	pageSize          = 100
	repetitions       = 9
	warmups           = 2
)

var reports = []string{"funnel", "demand", "cancellations", "performance", "insert_applications", "insert_contracts"}

func main() {
	gist := flag.Bool("gist", false, "compare Q8 date predicates on schema 004")
	view := flag.Bool("view", false, "render existing text plans without PostgreSQL")
	scale := flag.Int("scale", 1, "number of 2000-apartment portfolios")
	out := flag.String("out", "bench/local", "directory for plans and measurements")
	flag.Parse()
	if *view {
		if err := render(*out, *gist); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *scale < 1 {
		log.Fatal("scale must be positive")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := run(ctx, *scale, *out, *gist); err != nil {
		log.Fatal(err)
	}
}

func config(ctx context.Context) (*pgx.ConnConfig, error) {
	if dsn := os.Getenv("BENCH_DATABASE_URL"); dsn != "" {
		return pgx.ParseConfig(dsn)
	}
	port, err := exec.CommandContext(ctx, "docker", "compose", "port", "db", "5432").Output()
	if err != nil {
		return nil, fmt.Errorf("start the Compose database or set BENCH_DATABASE_URL: %w", err)
	}
	addr := strings.TrimSpace(string(port))
	if !strings.HasPrefix(addr, "127.0.0.1:") {
		return nil, errors.New("expected a local Compose database")
	}
	cfg, err := pgx.ParseConfig("postgres://cian@" + addr + "/cian?sslmode=disable")
	if err != nil {
		return nil, err
	}
	pass, err := exec.CommandContext(ctx, "docker", "compose", "exec", "-T", "db", "printenv", "POSTGRES_PASSWORD").Output()
	if err != nil {
		return nil, err
	}
	cfg.Password = strings.TrimRight(string(pass), "\r\n")
	return cfg, nil
}

func run(ctx context.Context, scale int, out string, gist bool) (err error) {
	cfg, err := config(ctx)
	if err != nil {
		return err
	}
	admin, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer admin.Close(context.Background())
	name := "cian_bench_" + strings.ToLower(rand.Text())
	quoted := pgx.Identifier{name}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quoted); err != nil {
		return err
	}
	log.Printf("created %s", name)
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 30*time.Second)
		defer stop()
		if _, e := admin.Exec(cleanup, "DROP DATABASE "+quoted+" WITH (FORCE)"); e != nil {
			err = errors.Join(err, fmt.Errorf("remove %s: %w", name, e))
		} else {
			log.Printf("removed %s", name)
		}
	}()
	cfg.Database = name
	cfg.RuntimeParams["timezone"] = "Europe/Moscow"
	cfg.RuntimeParams["DateStyle"] = "ISO, YMD"
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	db, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close(context.Background())
	var actual string
	if err = db.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil {
		return err
	}
	if actual != name {
		return errors.New("refusing to benchmark outside the new database")
	}
	if _, err = db.Exec(ctx, fmt.Sprintf("SET bench.scale = '%d'", scale)); err != nil {
		return err
	}
	for _, file := range []string{"migrations/001_init.sql", "migrations/002_payment_keys.sql", "migrations/003_analytics.sql", "bench/seed.sql"} {
		if err = script(ctx, db, file); err != nil {
			return err
		}
	}
	if gist {
		if err = script(ctx, db, "migrations/004_report_indexes.sql"); err != nil {
			return err
		}
	}
	if _, err = db.Exec(ctx, "VACUUM (ANALYZE)"); err != nil {
		return err
	}
	info, err := metadata(ctx, db)
	if err != nil {
		return err
	}
	workloads := reports
	if gist {
		workloads = []string{"performance"}
	}
	records := make([]measurement, 0, len(workloads)*2)
	hashes := map[string]string{}
	for _, phase := range []string{"before", "after"} {
		if phase == "after" && !gist {
			// Discard aborted write-probe tuples before building the new indexes.
			if _, err = db.Exec(ctx, "VACUUM"); err != nil {
				return err
			}
			if err = script(ctx, db, "migrations/004_report_indexes.sql"); err != nil {
				return err
			}
			if _, err = db.Exec(ctx, "ANALYZE applications, contracts"); err != nil {
				return err
			}
		}
		for _, name := range workloads {
			m, e := measure(ctx, db, phase, name, gist && phase == "before")
			if e != nil {
				return fmt.Errorf("%s %s: %w", phase, name, e)
			}
			if phase == "after" && hashes[name] != m.hash {
				return fmt.Errorf("changed results for %s", name)
			}
			hashes[name] = m.hash
			records = append(records, m)
			log.Printf("%s %s: %.3f ms", phase, name, m.median().ms)
		}
	}
	var indexes string
	if gist {
		return save(out, info, "", records)
	}
	err = db.QueryRow(ctx, `SELECT string_agg(indexrelname || ': ' || pg_relation_size(indexrelid) || ' bytes', ', ' ORDER BY indexrelname)
 FROM pg_stat_user_indexes WHERE indexrelname IN ('applications_submitted_listing_idx','contracts_start_apartment_idx')`).Scan(&indexes)
	if err != nil {
		return err
	}
	return save(out, info, indexes, records)
}

func script(ctx context.Context, db *pgx.Conn, file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	log.Println(file)
	_, err = db.Exec(ctx, "BEGIN;\n"+string(data)+"\nCOMMIT;")
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	return nil
}

func metadata(ctx context.Context, db *pgx.Conn) (string, error) {
	var info string
	err := db.QueryRow(ctx, `SELECT json_build_object(
 'PostgreSQL',version(),'shared_buffers',current_setting('shared_buffers'),
 'work_mem',current_setting('work_mem'),'block_size',current_setting('block_size'),
 'max_parallel_workers_per_gather',current_setting('max_parallel_workers_per_gather'),
 'users',(SELECT count(*) FROM users),'apartments',(SELECT count(*) FROM apartments),
 'listings',(SELECT count(*) FROM listings),'applications',(SELECT count(*) FROM applications),
 'contracts',(SELECT count(*) FROM contracts),'accruals',(SELECT count(*) FROM accruals),
 'payments',(SELECT count(*) FROM payments))::text`).Scan(&info)
	return info, err
}
