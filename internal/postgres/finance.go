package postgres

import (
	"context"

	"cian/internal/entity"
)

func (tx transaction) InsertAccruals(ctx context.Context, id int64, schedule []entity.Accrual) error {
	starts := make([]string, len(schedule))
	ends := make([]string, len(schedule))
	amounts := make([]int64, len(schedule))
	for i, a := range schedule {
		starts[i], ends[i], amounts[i] = a.StartDate, a.EndDate, a.AmountKopecks
	}
	_, err := tx.Exec(ctx, `INSERT INTO accruals(contract_id,start_date,end_date,amount_kopecks)
 SELECT $1,d.start_date::date,d.end_date::date,d.amount
 FROM unnest($2::text[],$3::text[],$4::bigint[]) AS d(start_date,end_date,amount)`, id, starts, ends, amounts)
	return err
}

func (tx transaction) VoidAccruals(ctx context.Context, id int64) error {
	_, err := tx.Exec(ctx, "UPDATE accruals SET status='VOID' WHERE contract_id=$1", id)
	return err
}

// Allocate payments in due-date order using the unpaid portion of the prefix
// ending at each accrual. The sum and the schedule share one statement snapshot.
func accruals(ctx context.Context, db querier, id int64) ([]entity.Accrual, error) {
	return many[entity.Accrual](ctx, db, `WITH ledger AS (
 SELECT a.*, CASE WHEN status='OPEN' THEN amount_kopecks ELSE 0 END AS active
 FROM accruals a WHERE contract_id=$1
 ), funds AS (
 SELECT COALESCE(sum(amount_kopecks),0) AS paid FROM payments WHERE contract_id=$1
 )
 SELECT id,contract_id,start_date::text,end_date::text,start_date::text AS due_date,
 amount_kopecks,status,allocated_payment(active,
 sum(active) OVER (ORDER BY start_date ROWS UNBOUNDED PRECEDING),paid) AS paid_kopecks
 FROM ledger CROSS JOIN funds ORDER BY ledger.start_date`, id)
}

func (s *Store) Accruals(ctx context.Context, id int64) ([]entity.Accrual, error) {
	return accruals(ctx, s.pool, id)
}

func (tx transaction) Accruals(ctx context.Context, id int64) ([]entity.Accrual, error) {
	return accruals(ctx, tx, id)
}
