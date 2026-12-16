package core

import (
	"context"

	"cian/internal/entity"
)

func (s *Service) Report(ctx context.Context, actor entity.Actor, id int64) (entity.Report, error) {
	schedule, err := s.Accruals(ctx, actor, id)
	if err != nil {
		return entity.Report{}, err
	}
	return Summarize(id, schedule, s.today()), nil
}

func (s *Service) Reports(ctx context.Context, actor entity.Actor, from, to string, page Page) ([]entity.Report, error) {
	if !actor.IsParticipant() {
		return nil, ErrForbidden
	}
	if !page.valid() {
		return nil, ErrInvalid
	}
	if _, _, err := period(from, to); err != nil {
		return nil, err
	}
	return s.store.Reports(ctx, actor, from, to, s.today(), page)
}
