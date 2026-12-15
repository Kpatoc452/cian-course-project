package core

import (
	"context"

	"cian/internal/entity"
)

func (s *Service) Accruals(ctx context.Context, actor entity.Actor, id int64) ([]entity.Accrual, error) {
	if _, err := s.Contract(ctx, actor, id); err != nil {
		return nil, err
	}
	return s.store.Accruals(ctx, id)
}
