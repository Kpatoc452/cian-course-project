package core

import (
	"context"
	"strings"

	"cian/internal/entity"
)

func (s *Service) Payments(ctx context.Context, actor entity.Actor, id int64, page Page) ([]entity.Payment, error) {
	if !page.valid() {
		return nil, ErrInvalid
	}
	if _, err := s.Contract(ctx, actor, id); err != nil {
		return nil, err
	}
	return s.store.Payments(ctx, id, page)
}

const maxIdempotencyKeyLength = 128

func (s *Service) Pay(ctx context.Context, actor entity.Actor, id int64, input entity.PaymentDetails, key string) (entity.Payment, bool, error) {
	if actor.Role != entity.RoleLandlord {
		return entity.Payment{}, false, ErrForbidden
	}
	key = strings.TrimSpace(key)
	input.Reference = strings.TrimSpace(input.Reference)
	if !entity.ValidText(key, 1, maxIdempotencyKeyLength) || !input.Valid() {
		return entity.Payment{}, false, ErrInvalid
	}
	var payment entity.Payment
	var created bool
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		c, err := tx.LockContract(ctx, id)
		if err != nil {
			return err
		}
		if c.LandlordID != actor.ID {
			return ErrNotFound
		}
		// A retry can arrive after the final payment or even after completion.
		matches, err := tx.MatchingPayments(ctx, id, input.Method, input.Reference, key)
		if err != nil {
			return err
		}
		if len(matches) > 0 {
			if len(matches) != 1 || !matches[0].Matches(id, input) {
				return ErrConflict
			}
			payment = matches[0]
			// A receipt replay can introduce another key for the same payment.
			return tx.BindPaymentKey(ctx, payment.ID, key)
		}
		if c.Status != entity.ContractConfirmed {
			return ErrConflict
		}
		schedule, err := tx.Accruals(ctx, id)
		if err != nil {
			return err
		}
		if input.AmountKopecks > Summarize(id, schedule, s.today()).BalanceKopecks {
			return ErrConflict
		}
		payment, err = tx.InsertPayment(ctx, id, input)
		if err != nil {
			return err
		}
		if err = tx.BindPaymentKey(ctx, payment.ID, key); err != nil {
			return err
		}
		created = true
		return tx.Audit(ctx, actor.ID, "PAYMENT_RECORDED", "payment", payment.ID)
	})
	if err != nil {
		return entity.Payment{}, false, err
	}
	return payment, created, nil
}
