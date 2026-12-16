package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Hold the apartment until two distinct API backends are waiting for locks.
// The controller never changes the row. Only managed fixtures expose a DB URL.
func bookingBarrier(t *testing.T, apartment int64) func() {
	if fixtureURL == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	t.Cleanup(cancel)
	db, err := pgx.Connect(ctx, fixtureURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(context.Background()) })
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err = tx.Exec(ctx, "SELECT id FROM apartments WHERE id=$1 FOR NO KEY UPDATE", apartment); err != nil {
		t.Fatal(err)
	}
	return func() {
		for {
			var pids []int32
			// Follow both the direct blocker and waiters queued behind the first request.
			err := tx.QueryRow(ctx, `WITH RECURSIVE blocked(pid) AS (
    SELECT pg_backend_pid()
    UNION
    SELECT l.pid FROM blocked b JOIN pg_locks l ON NOT l.granted AND b.pid=ANY(pg_blocking_pids(l.pid))
   ) SELECT ARRAY(SELECT pid FROM blocked WHERE pid<>pg_backend_pid())`).Scan(&pids)
			if err != nil {
				t.Fatalf("waiting for two blocked sessions: %v", err)
			}
			if len(pids) >= 2 {
				t.Logf("concurrent booking backend PIDs %v", pids)
				if err = tx.Rollback(ctx); err != nil {
					t.Fatal(err)
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}
