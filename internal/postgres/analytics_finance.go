package postgres

import (
	"cian/internal/entity"
)

func revenueQuery() analyticsStatement {
	const sql = `SELECT date_trunc('month', payment_day::timestamp)::date::text AS month, method,
       sum(payment_count)::bigint AS payment_count,
       sum(paid_kopecks)::bigint AS paid_kopecks
FROM mv_daily_payments
WHERE landlord_id = $1 AND payment_day >= $2::text::date AND payment_day < $3::text::date
GROUP BY month, method
ORDER BY month, method
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Revenue]}
}

func arrearsQuery() analyticsStatement {
	const sql = `WITH selected AS (
    SELECT contract_id, apartment_id
    FROM v_rental_contracts
    WHERE landlord_id = $1 AND status <> 'CANCELLED'
      AND start_date >= $2::text::date AND start_date < $3::text::date
), funds AS (
    SELECT p.contract_id, sum(p.amount_kopecks) AS paid
    FROM selected c JOIN payments p ON p.contract_id = c.contract_id
    GROUP BY p.contract_id
), schedule AS (
    SELECT c.contract_id, c.apartment_id, a.start_date, a.amount_kopecks,
           coalesce(f.paid, 0) AS paid,
           coalesce(sum(a.amount_kopecks) OVER (
               PARTITION BY c.contract_id ORDER BY a.start_date, a.id
               ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING
           ), 0) AS earlier_charges
    FROM selected c
    JOIN accruals a ON a.contract_id = c.contract_id AND a.status = 'OPEN'
    LEFT JOIN funds f ON f.contract_id = c.contract_id
), allocated AS (
    SELECT contract_id, apartment_id, amount_kopecks, paid, start_date,
           amount_kopecks - least(amount_kopecks, greatest(paid - earlier_charges, 0)) AS unpaid,
           start_date < (statement_timestamp() AT TIME ZONE 'Europe/Moscow')::date AS past_due
    FROM schedule
)
SELECT contract_id, apartment_id, sum(amount_kopecks)::bigint AS accrued_kopecks,
       paid::bigint AS paid_kopecks, sum(unpaid)::bigint AS balance_kopecks,
       (sum(unpaid) FILTER (WHERE past_due))::bigint AS overdue_kopecks,
       (min(start_date) FILTER (WHERE past_due AND unpaid > 0))::text AS first_overdue_date
FROM allocated
GROUP BY contract_id, apartment_id, paid
HAVING sum(unpaid) FILTER (WHERE past_due) > 0
ORDER BY contract_id
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Arrears]}
}

func performanceQuery() analyticsStatement {
	const sql = `WITH stays AS (
    SELECT contract_id, apartment_id, start_date, end_date
    FROM v_rental_contracts
    WHERE landlord_id = $1 AND status <> 'CANCELLED'
      AND daterange(start_date, end_date, '[)') && daterange($2::text::date, $3::text::date, '[)')
), occupancy AS (
    SELECT apartment_id,
           sum(least(end_date, $3::text::date) - greatest(start_date, $2::text::date)) AS occupied_days
    FROM stays
    GROUP BY apartment_id
), started AS (
    SELECT contract_id, apartment_id FROM stays WHERE start_date >= $2::text::date
), charges AS (
    SELECT a.contract_id, sum(a.amount_kopecks) AS accrued
    FROM started c JOIN accruals a ON a.contract_id = c.contract_id AND a.status = 'OPEN'
    GROUP BY a.contract_id
), funds AS (
    SELECT p.contract_id, sum(p.amount_kopecks) AS paid
    FROM started c JOIN payments p ON p.contract_id = c.contract_id
    GROUP BY p.contract_id
), finance AS (
    SELECT c.apartment_id, sum(a.accrued) AS accrued, sum(f.paid) AS paid
    FROM started c
    LEFT JOIN charges a ON a.contract_id = c.contract_id
    LEFT JOIN funds f ON f.contract_id = c.contract_id
    GROUP BY c.apartment_id
), totals AS (
    SELECT p.id AS apartment_id, coalesce(o.occupied_days, 0) AS occupied_days,
           coalesce(f.accrued, 0)::bigint AS accrued_kopecks,
           coalesce(f.paid, 0)::bigint AS paid_kopecks
    FROM apartments p
    LEFT JOIN occupancy o ON o.apartment_id = p.id
    LEFT JOIN finance f ON f.apartment_id = p.id
    WHERE p.landlord_id = $1
)
SELECT dense_rank() OVER (ORDER BY paid_kopecks DESC) AS position, apartment_id, occupied_days,
       round(100.0 * occupied_days / ($3::text::date - $2::text::date), 2)::float8 AS occupancy_pct,
       accrued_kopecks, paid_kopecks, accrued_kopecks - paid_kopecks AS balance_kopecks
FROM totals
ORDER BY position, apartment_id
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Performance]}
}
