package core

import (
	"context"

	"cian/internal/entity"
)

func (s *Service) Contracts(ctx context.Context, actor entity.Actor, page Page) ([]entity.Contract, error) {
	if !actor.IsParticipant() {
		return nil, ErrForbidden
	}
	if !page.valid() {
		return nil, ErrInvalid
	}
	return s.store.Contracts(ctx, actor, page)
}

func (s *Service) Contract(ctx context.Context, actor entity.Actor, id int64) (entity.Contract, error) {
	if !actor.IsParticipant() {
		return entity.Contract{}, ErrForbidden
	}
	c, err := s.store.Contract(ctx, id)
	if err != nil {
		return entity.Contract{}, err
	}
	if !actor.IsParty(c.LandlordID, c.TenantID) {
		return entity.Contract{}, ErrNotFound
	}
	return c, nil
}

func (s *Service) Cancel(ctx context.Context, actor entity.Actor, id int64) (entity.Contract, error) {
	return s.closeContract(ctx, actor, id, entity.ContractCancelled)
}

func (s *Service) Complete(ctx context.Context, actor entity.Actor, id int64) (entity.Contract, error) {
	return s.closeContract(ctx, actor, id, entity.ContractCompleted)
}

func (s *Service) closeContract(ctx context.Context, actor entity.Actor, id int64, status string) (entity.Contract, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Contract{}, ErrForbidden
	}
	var c entity.Contract
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		c, err = tx.LockContract(ctx, id)
		if err != nil {
			return err
		}
		if c.LandlordID != actor.ID {
			return ErrNotFound
		}
		if c.Status != entity.ContractConfirmed {
			return ErrConflict
		}
		schedule, err := tx.Accruals(ctx, id)
		if err != nil {
			return err
		}
		today := s.today()
		report := Summarize(id, schedule, today)
		if status == entity.ContractCancelled {
			if !c.CanCancel(today, report) {
				return ErrConflict
			}
			if err = tx.VoidAccruals(ctx, id); err != nil {
				return err
			}
		} else if status != entity.ContractCompleted || !c.CanComplete(today, report) {
			return ErrConflict
		}
		if err = tx.SetContractStatus(ctx, id, status); err != nil {
			return err
		}
		c.Status = status
		return tx.Audit(ctx, actor.ID, "CONTRACT_"+status, "contract", id)
	})
	return committed(c, err)
}
