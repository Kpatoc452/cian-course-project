package postgres

import (
	"context"
	"encoding/json"

	"cian/internal/core"

	"github.com/jackc/pgx/v5"
)

func (s *Store) Events(ctx context.Context, p core.Page) ([]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, "SELECT row_to_json(e) FROM audit_events e ORDER BY id DESC LIMIT $1 OFFSET $2", p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}
func (s *Store) Denied(ctx context.Context, actor *int64, path string, status int) error {
	_, err := s.pool.Exec(ctx, "INSERT INTO audit_events(actor_id,action,entity_type,entity_id,details) VALUES($1,'ACCESS_DENIED','request',$1,jsonb_build_object('route',$2::text,'status',$3::int))", actor, path, status)
	return err
}

func (tx transaction) Audit(ctx context.Context, actorID int64, action, entityType string, id int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO audit_events(actor_id,action,entity_type,entity_id) VALUES ($1,$2,$3,$4)`, actorID, action, entityType, id)
	return err
}
