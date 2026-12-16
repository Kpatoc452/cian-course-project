package core

import (
	"context"
	"strings"

	"cian/internal/entity"
)

func (s *Service) Reviews(ctx context.Context, a entity.Actor, p Page) ([]entity.Review, error) {
	if !a.IsParticipant() {
		return nil, ErrForbidden
	}
	if !p.valid() {
		return nil, ErrInvalid
	}
	return s.store.Reviews(ctx, a, p)
}

func (s *Service) Review(ctx context.Context, a entity.Actor, id int64) (entity.Review, error) {
	if !a.IsParticipant() {
		return entity.Review{}, ErrForbidden
	}
	if id < 1 {
		return entity.Review{}, ErrInvalid
	}
	return s.store.Review(ctx, a, id)
}

func (s *Service) changeReview(ctx context.Context, a entity.Actor, id int64, event string, change func(Tx) error) error {
	if a.Role != entity.RoleTenant || a.ID <= 0 {
		return ErrForbidden
	}
	if id < 1 {
		return ErrInvalid
	}
	return s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.LockContract(ctx, id)
		if err != nil {
			return err
		}
		if c.TenantID != a.ID {
			return ErrNotFound
		}
		if c.Status != entity.ContractCompleted {
			return ErrConflict
		}
		if err = change(tx); err != nil {
			return err
		}
		return tx.Audit(ctx, a.ID, event, "review", id)
	})
}

func (s *Service) CreateReview(ctx context.Context, a entity.Actor, input entity.ReviewInput) (entity.Review, error) {
	input.Comment = strings.TrimSpace(input.Comment)
	if !input.Valid() {
		return entity.Review{}, ErrInvalid
	}
	var out entity.Review
	err := s.changeReview(ctx, a, input.ContractID, "REVIEW_CREATED", func(tx Tx) error {
		var e error
		out, e = tx.InsertReview(ctx, input)
		return e
	})
	return committed(out, err)
}

func (s *Service) UpdateReview(ctx context.Context, a entity.Actor, id int64, input entity.ReviewDetails) (entity.Review, error) {
	input.Comment = strings.TrimSpace(input.Comment)
	if !input.Valid() {
		return entity.Review{}, ErrInvalid
	}
	var out entity.Review
	err := s.changeReview(ctx, a, id, "REVIEW_UPDATED", func(tx Tx) error {
		var e error
		out, e = tx.UpdateReview(ctx, id, input)
		return e
	})
	return committed(out, err)
}

func (s *Service) DeleteReview(ctx context.Context, a entity.Actor, id int64) error {
	return s.changeReview(ctx, a, id, "REVIEW_DELETED", func(tx Tx) error {
		return tx.DeleteReview(ctx, id)
	})
}
