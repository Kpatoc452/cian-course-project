package core

import (
	"context"

	"cian/internal/entity"
)

func (s *Service) Apply(ctx context.Context, actor entity.Actor, input entity.ApplicationTerms) (entity.Application, error) {
	if actor.Role != entity.RoleTenant {
		return entity.Application{}, ErrForbidden
	}
	if input.ListingID <= 0 {
		return entity.Application{}, ErrInvalid
	}
	if _, _, err := rentalPeriod(input.StartDate, input.EndDate); err != nil {
		return entity.Application{}, err
	}
	var a entity.Application
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		l, err := tx.PublishedListing(ctx, input.ListingID)
		if err != nil {
			return err
		}
		if input.StartDate < s.today() {
			return ErrInvalid
		}
		free, err := tx.Available(ctx, l.ApartmentID, input.StartDate, input.EndDate)
		if err != nil {
			return err
		}
		if !free {
			return ErrConflict
		}
		a = l.NewApplication(actor.ID, input)
		a.ID, err = tx.InsertApplication(ctx, a)
		if err != nil {
			return err
		}
		return tx.Audit(ctx, actor.ID, "APPLICATION_SUBMITTED", "application", a.ID)
	})
	return committed(a, err)
}

func (s *Service) Applications(ctx context.Context, actor entity.Actor, page Page) ([]entity.Application, error) {
	if !actor.IsParticipant() {
		return nil, ErrForbidden
	}
	if !page.valid() {
		return nil, ErrInvalid
	}
	return s.store.Applications(ctx, actor, page)
}

func (s *Service) Withdraw(ctx context.Context, actor entity.Actor, id int64) (entity.Application, error) {
	if actor.Role != entity.RoleTenant {
		return entity.Application{}, ErrForbidden
	}
	return s.closeApplication(ctx, actor, id, entity.ApplicationWithdrawn)
}

func (s *Service) Reject(ctx context.Context, actor entity.Actor, id int64) (entity.Application, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Application{}, ErrForbidden
	}
	return s.closeApplication(ctx, actor, id, entity.ApplicationRejected)
}

func (s *Service) closeApplication(ctx context.Context, actor entity.Actor, id int64, status string) (entity.Application, error) {
	var a entity.Application
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		var err error
		a, err = tx.LockApplication(ctx, id)
		if err != nil {
			return err
		}
		if !actor.IsParty(a.LandlordID, a.TenantID) {
			return ErrNotFound
		}
		if a.Status != entity.ApplicationSubmitted {
			return ErrConflict
		}
		if err = tx.SetApplicationStatus(ctx, id, status); err != nil {
			return err
		}
		a.Status = status
		return tx.Audit(ctx, actor.ID, "APPLICATION_"+status, "application", id)
	})
	return committed(a, err)
}

func (s *Service) Accept(ctx context.Context, actor entity.Actor, id int64) (entity.Contract, bool, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Contract{}, false, ErrForbidden
	}
	var c entity.Contract
	var created bool
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		a, err := tx.LockApplication(ctx, id)
		if err != nil {
			return err
		}
		if a.LandlordID != actor.ID {
			return ErrNotFound
		}
		if a.Status == entity.ApplicationAccepted {
			c, err = tx.ContractForApplication(ctx, id)
			return err
		}
		if !a.CanAccept(s.today()) {
			return ErrConflict
		}
		schedule, err := BuildSchedule(a.RentalType, a.RateKopecks, a.StartDate, a.EndDate)
		if err != nil {
			return err
		}
		if err = tx.SetApplicationStatus(ctx, id, entity.ApplicationAccepted); err != nil {
			return err
		}
		// The database enforces non-overlap even across different listing types.
		c, err = tx.InsertContract(ctx, a)
		if err != nil {
			return err
		}
		if err = tx.InsertAccruals(ctx, c.ID, schedule); err != nil {
			return err
		}
		if err = tx.Audit(ctx, actor.ID, "APPLICATION_ACCEPTED", "application", id); err != nil {
			return err
		}
		created = true
		return tx.Audit(ctx, actor.ID, "CONTRACT_CONFIRMED", "contract", c.ID)
	})
	if err != nil {
		return entity.Contract{}, false, err
	}
	return c, created, nil
}
