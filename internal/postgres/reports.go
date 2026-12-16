package postgres

import (
	"context"

	"cian/internal/core"
	"cian/internal/entity"
)

func (s *Store) Reports(ctx context.Context, actor entity.Actor, from, to, today string, page core.Page) ([]entity.Report, error) {
	// Page the contracts first. Separate aggregates prevent an M x N join.
	return many[entity.Report](ctx, s.pool, `WITH visible AS (
 SELECT c.id FROM contracts c JOIN applications a ON a.id=c.application_id
 JOIN apartments p ON p.id=c.apartment_id
 WHERE `+partyScope+` AND c.start_date >= $3::text::date AND c.start_date < $4::text::date
 ORDER BY c.id DESC LIMIT $6 OFFSET $7
 )
 SELECT v.id AS contract_id,total::bigint AS total_kopecks,paid::bigint AS paid_kopecks,
 (total-paid)::bigint AS balance_kopecks,overdue_amount(due,paid) AS overdue_kopecks,
 voided::bigint AS voided_kopecks
 FROM visible v
 CROSS JOIN LATERAL (
 SELECT coalesce(sum(amount_kopecks) FILTER (WHERE status='OPEN'),0) AS total,
 coalesce(sum(amount_kopecks) FILTER (WHERE status='OPEN' AND start_date<$5::text::date),0) AS due,
 coalesce(sum(amount_kopecks) FILTER (WHERE status='VOID'),0) AS voided
 FROM accruals WHERE contract_id=v.id
 ) charges
 CROSS JOIN LATERAL (
 SELECT coalesce(sum(amount_kopecks),0) AS paid FROM payments WHERE contract_id=v.id
 ) funds ORDER BY v.id DESC`, actor.Role, actor.ID, from, to, today, page.Limit, page.Offset)
}
