package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const migrationLockID int64 = 593804214

// Only the two removed comments distinguish these revisions of migration 004.
func checksumMatches(name, saved, current string) bool {
	const original = "9e397941e4eb75df590e130397464848a14dca715d2a1af44ceecac5d0b6cbdc"
	const cleaned = "888f7ea7d4cdd86c85df5b270d2492b00ee8a8a8b47245bcdea9b95ea196f7a4"
	return saved == current || (name == "004_report_indexes.sql" && saved == original && current == cleaned)
}

//go:embed *.sql
var files embed.FS

// Apply serializes concurrent startups and refuses to overwrite applied history.
func Apply(ctx context.Context, p *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLockID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations(name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())"); err != nil {
			return err
		}
		names, err := fs.Glob(files, "*.sql")
		if err != nil {
			return err
		}
		for _, name := range names {
			b, err := files.ReadFile(name)
			if err != nil {
				return err
			}
			sum := fmt.Sprintf("%x", sha256.Sum256(b))
			var saved string
			err = tx.QueryRow(ctx, "SELECT checksum FROM schema_migrations WHERE name=$1", name).Scan(&saved)
			if err == nil {
				if !checksumMatches(name, saved, sum) {
					return fmt.Errorf("migration %s has changed since application", name)
				}
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if _, err = tx.Exec(ctx, string(b)); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations(name,checksum) VALUES($1,$2)", name, sum); err != nil {
				return err
			}
		}
		return nil
	})
}
