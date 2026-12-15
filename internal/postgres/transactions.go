package postgres

import (
	"context"

	"cian/internal/core"

	"github.com/jackc/pgx/v5"
)

type transaction struct{ pgx.Tx }

func (s *Store) WithinTx(ctx context.Context, fn func(core.Tx) error) error {
	opts := pgx.TxOptions{IsoLevel: pgx.ReadCommitted}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		return fn(transaction{tx})
	})
	return translate(err)
}
