package auth

import (
	"context"
	"encoding/json"

	"cian/internal/core"
	"cian/internal/entity"
)

func (s *Service) Audit(ctx context.Context, a entity.Actor, p core.Page) ([]json.RawMessage, error) {
	if a.Role != entity.RoleAdmin {
		return nil, core.ErrForbidden
	}

	return s.store.Events(ctx, p)
}

func (s *Service) Denied(ctx context.Context, actor *int64, path string, status int) error {
	return s.store.Denied(ctx, actor, path, status)
}
