package postgres

import (
	"context"

	"cian/internal/core"
	"cian/internal/entity"
)

const paymentFields = "id, contract_id, amount_kopecks, method, reference, created_at"

func (s *Store) Payments(ctx context.Context, id int64, page core.Page) ([]entity.Payment, error) {
	return many[entity.Payment](ctx, s.pool, `SELECT `+paymentFields+` FROM payments
 WHERE contract_id=$1 ORDER BY id DESC LIMIT $2 OFFSET $3`, id, page.Limit, page.Offset)
}

func (tx transaction) MatchingPayments(ctx context.Context, id int64, method, ref, key string) ([]entity.Payment, error) {
	return many[entity.Payment](ctx, tx, `SELECT `+paymentFields+` FROM payments
 WHERE (contract_id=$1 AND method=$2 AND reference=$3)
    OR id=(SELECT payment_id FROM payment_keys WHERE idempotency_key=$4)`, id, method, ref, key)
}

func (tx transaction) InsertPayment(ctx context.Context, id int64, p entity.PaymentDetails) (entity.Payment, error) {
	return one[entity.Payment](ctx, tx, `INSERT INTO payments(contract_id,amount_kopecks,method,reference)
 VALUES ($1,$2,$3,$4) RETURNING `+paymentFields, id, p.AmountKopecks, p.Method, p.Reference)
}

func (tx transaction) BindPaymentKey(ctx context.Context, paymentID int64, key string) error {
	// Contract locking serializes retries for this payment. Across contracts,
	// a competing claim on the same key must fail with a unique violation.
	_, err := tx.Exec(ctx, `INSERT INTO payment_keys (idempotency_key, payment_id)
 SELECT $1, $2 WHERE NOT EXISTS (
    SELECT 1 FROM payment_keys WHERE idempotency_key=$1 AND payment_id=$2
 )`, key, paymentID)
	return err
}
