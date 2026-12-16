package postgres

import (
	"context"
	"errors"
	"time"

	"cian/internal/core"
	"cian/internal/entity"

	"github.com/jackc/pgx/v5"
)

const sessionLifetime = 12 * time.Hour

func (s *Store) IssueSession(ctx context.Context, id int64, hash []byte) (expires time.Time, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var active bool
		if e := tx.QueryRow(ctx, "SELECT NOT blocked FROM users WHERE id=$1 FOR UPDATE", id).Scan(&active); e != nil {
			return e
		}
		if !active {
			return core.ErrUnauthorized
		}
		if _, e := tx.Exec(ctx, "DELETE FROM sessions WHERE user_id=$1 AND expires_at <= now()", id); e != nil {
			return e
		}
		return tx.QueryRow(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+$3::interval) RETURNING expires_at", hash, id, sessionLifetime).Scan(&expires)
	})
	return
}

func (s *Store) SessionActor(ctx context.Context, hash []byte) (a entity.Actor, err error) {
	err = s.pool.QueryRow(ctx, "SELECT u.id,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now() AND NOT u.blocked", hash).Scan(&a.ID, &a.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		err = core.ErrUnauthorized
	}
	return
}

func (s *Store) Revoke(ctx context.Context, hash []byte) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM sessions WHERE token_hash=$1", hash)
	return err
}
