package main

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	"cian/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestParseCSV(t *testing.T) {
	const header = "owner_email,city,address,rooms,area_m2,description\n"
	valid := " Owner@Example.test , Омск ,\"Полевая, 2\",1,35,\n"
	rows, err := parseCSV(strings.NewReader("\uFEFF" + header + valid))
	if err != nil || len(rows) != 1 || rows[0].City != "Омск" || rows[0].Address != "Полевая, 2" || rows[0].owner != "owner@example.test" {
		t.Fatalf("rows %v, error %v", rows, err)
	}
	for _, bad := range []string{"", header, valid, header + valid + "x,x,x,0,1,", header + "a,b,c,one,2,", header + "a,b,c,1,-1,", header + "a,b,c,2,1", header + "a,b,c,1,1,\x00"} {
		if _, err := parseCSV(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestDemoAndAtomicImport(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to test data loading")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.ConnectConfig(ctx, cfg.ConnConfig.Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	cfg.ConnConfig.Database = "cian_data_" + rand.Text()
	name := pgx.Identifier{cfg.ConnConfig.Database}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	}()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = migrations.Apply(ctx, db); err != nil {
		t.Fatal(err)
	}
	load := func(tx pgx.Tx) error { return seed(ctx, tx, "disabled") }
	if err = pgx.BeginFunc(ctx, db, load); err != nil {
		t.Fatal(err)
	}
	if err = pgx.BeginFunc(ctx, db, load); err == nil {
		t.Fatal("duplicate seed")
	}
	count := func(table string, want int) {
		t.Helper()
		var got int
		if err := db.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d, err=%v", table, got, want, err)
		}
	}
	count("applications", 480)
	count("contracts", 360)
	count("accruals", 360)
	count("payments", 280)
	count("reviews", 40)
	f, err := os.Open("apartments.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := parseCSV(f)
	if err != nil {
		t.Fatal(err)
	}
	insert := func(tx pgx.Tx) error { return insertApartments(ctx, tx, rows) }
	rows[1].owner = "tenant-1@example.test"
	if err = pgx.BeginFunc(ctx, db, insert); err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("bad owner: %v", err)
	}
	count("apartments", 44)
	rows[1].owner = "owner-2@example.test"
	if err = pgx.BeginFunc(ctx, db, insert); err != nil {
		t.Fatal(err)
	}
	count("apartments", 46)
}
