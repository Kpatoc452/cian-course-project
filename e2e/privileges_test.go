package e2e

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var runtimeURL, runtimePassword string

func TestRuntimePrivileges(t *testing.T) {
	if runtimeURL == "" {
		t.Skip("requires isolated E2E_DATABASE_URL mode")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cfg, err := pgx.ParseConfig(runtimeURL)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Password = runtimePassword
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	for _, statement := range []string{
		"CREATE TABLE public.permission_probe(id bigint)",
		"SELECT * FROM schema_migrations LIMIT 0",
		"DELETE FROM payments WHERE false",
		"UPDATE audit_events SET details = '{}' WHERE false",
		"UPDATE users SET role = 'ADMIN' WHERE false",
	} {
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, statement)
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
			t.Fatal(rollbackErr)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: expected insufficient_privilege, got %v", statement, err)
		}
	}
}
