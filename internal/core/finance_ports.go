package core

import (
	"context"

	"cian/internal/entity"
)

type FinanceAPI interface {
	Accruals(context.Context, entity.Actor, int64) ([]entity.Accrual, error)
	Pay(context.Context, entity.Actor, int64, entity.PaymentDetails, string) (entity.Payment, bool, error)
	Payments(context.Context, entity.Actor, int64, Page) ([]entity.Payment, error)
}

type FinanceRepository interface {
	Accruals(context.Context, int64) ([]entity.Accrual, error)
	Payments(context.Context, int64, Page) ([]entity.Payment, error)
}

type FinanceTx interface {
	InsertAccruals(context.Context, int64, []entity.Accrual) error
	Accruals(context.Context, int64) ([]entity.Accrual, error)
	VoidAccruals(context.Context, int64) error
	MatchingPayments(ctx context.Context, contractID int64, method, reference, key string) ([]entity.Payment, error)
	InsertPayment(context.Context, int64, entity.PaymentDetails) (entity.Payment, error)
	BindPaymentKey(ctx context.Context, paymentID int64, key string) error
}
