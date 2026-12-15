// Package postgres implements the application's storage ports using pgx.
package postgres

import (
	"context"
	"errors"

	"cian/internal/core"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ core.Store = (*Store)(nil)

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func one[T any](ctx context.Context, db querier, sql string, args ...any) (T, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		var zero T
		return zero, translate(err)
	}
	value, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[T])
	return value, translate(err)
}

func many[T any](ctx context.Context, db querier, sql string, args ...any) ([]T, error) {
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, translate(err)
	}
	values, err := pgx.CollectRows(rows, pgx.RowToStructByName[T])
	return values, translate(err)
}

// PostgreSQL SQLSTATE codes handled by this adapter.
const (
	uniqueViolation     = "23505"
	exclusionViolation  = "23P01"
	foreignKeyViolation = "23503"
	stringTruncation    = "22001"
	numericOutOfRange   = "22003"
	invalidEncoding     = "22021"
)

func translate(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return core.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case uniqueViolation, exclusionViolation:
			return core.ErrConflict
		case foreignKeyViolation:
			return core.ErrNotFound
		// The core validates user input before writing. A failed CHECK
		// here signals an unexpected database invariant violation.
		case stringTruncation, numericOutOfRange, invalidEncoding:
			return core.ErrInvalid
		}
	}
	return err
}
