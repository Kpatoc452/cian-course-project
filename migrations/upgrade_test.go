package migrations

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"cian/internal/core"
	"cian/internal/entity"
	"cian/internal/postgres"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Start from the deployed 001 schema, before Apply can install newer files.
func legacyDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run upgrade tests")
	}
	ctx := t.Context()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.ConnectConfig(ctx, cfg.ConnConfig.Copy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	cfg.ConnConfig.Database = "cian_upgrade_" + rand.Text()
	name := pgx.Identifier{cfg.ConnConfig.Database}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+name); err != nil {
			t.Errorf("remove %s: %v", name, err)
		}
	})
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	schema, err := files.ReadFile("001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, string(schema)); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `CREATE TABLE schema_migrations(
  name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "INSERT INTO schema_migrations(name, checksum) VALUES ('001_init.sql', $1)", fmt.Sprintf("%x", sha256.Sum256(schema))); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestReportIndexChecksum(t *testing.T) {
	const name = "004_report_indexes.sql"
	const old = "9e397941e4eb75df590e130397464848a14dca715d2a1af44ceecac5d0b6cbdc"
	sql, err := files.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(sql))
	if !checksumMatches(name, old, sum) || !checksumMatches(name, sum, sum) {
		t.Fatal("known migration revision rejected")
	}
	if checksumMatches(name, old, "changed") || checksumMatches("other.sql", old, sum) {
		t.Fatal("unexpected migration revision accepted")
	}
}

func TestUpgradePreservesPaymentKeys(t *testing.T) {
	pool := legacyDatabase(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO users(email,password_hash,full_name,role)
 VALUES ('owner@example.test','unused','Owner','LANDLORD'),('tenant@example.test','unused','Tenant','TENANT');
 INSERT INTO apartments(landlord_id,city,address,rooms,area_m2) VALUES(1,'Москва','Лесная, 1',2,45);
 INSERT INTO listings(apartment_id,rental_type,rate_kopecks,status) VALUES(1,'SHORT_TERM',100000,'PUBLISHED');
 INSERT INTO applications(listing_id,tenant_id,start_date,end_date,rate_kopecks,status)
 VALUES(1,2,'2026-12-10','2026-12-13',100000,'ACCEPTED');
 INSERT INTO contracts(application_id,apartment_id,start_date,end_date)
 VALUES(1,1,'2026-12-10','2026-12-13');
 INSERT INTO accruals(contract_id,start_date,end_date,amount_kopecks)
 VALUES(1,'2026-12-10','2026-12-13',300000);
 INSERT INTO payments(contract_id,amount_kopecks,method,reference,idempotency_key)
 VALUES(1,10000,'CASH','R1','K1'),(1,20000,'CASH','R2','K2');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	service := core.New(postgres.New(pool))
	owner := entity.Actor{ID: 1, Role: "LANDLORD"}
	first := entity.PaymentDetails{AmountKopecks: 10000, Method: "CASH", Reference: "R1"}
	second := entity.PaymentDetails{AmountKopecks: 20000, Method: "CASH", Reference: "R2"}
	// Conflicting replays come first. A successful replay by reference could
	// otherwise recreate a lost key and hide a broken data migration.
	checkConflict := func(key string, input entity.PaymentDetails) {
		t.Helper()
		if _, created, err := service.Pay(ctx, owner, 1, input, key); created || !errors.Is(err, core.ErrConflict) {
			t.Fatalf("changed replay %s: created=%v err=%v, want conflict", key, created, err)
		}
	}
	checkConflict("K1", second)
	checkConflict("K2", first)
	checkReplay := func(key string, input entity.PaymentDetails, id int64) {
		t.Helper()
		p, created, err := service.Pay(ctx, owner, 1, input, key)
		if err != nil || created || p.ID != id || p.PaymentDetails != input {
			t.Fatalf("replay %s: payment=%+v created=%v err=%v, want original id %d", key, p, created, err, id)
		}
	}
	checkReplay("K1", first, 1)
	checkReplay("K2", second, 2)
	checkReplay("K3", first, 1)
	if err = Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	checkConflict("K3", entity.PaymentDetails{AmountKopecks: 10000, Method: "CASH", Reference: "R3"})
	checkReplay("K3", first, 1)
	var count, total int64
	if err = pool.QueryRow(ctx, "SELECT count(*),sum(amount_kopecks) FROM payments").Scan(&count, &total); err != nil || count != 2 || total != 30000 {
		t.Fatalf("payment ledger after upgrade: count=%d total=%d err=%v", count, total, err)
	}
}
