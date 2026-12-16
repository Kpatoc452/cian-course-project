package postgres

import (
	"cian/internal/entity"
)

func occupancyQuery() analyticsStatement {
	const sql = `WITH occupancy AS (
    SELECT p.id AS apartment_id,
           coalesce(sum(least(c.end_date, $3::text::date) - greatest(c.start_date, $2::text::date))
                    FILTER (WHERE c.contract_id IS NOT NULL), 0) AS occupied_days
    FROM apartments p
    LEFT JOIN v_rental_contracts c ON c.apartment_id = p.id
        AND c.status <> 'CANCELLED'
        AND c.start_date < $3::text::date AND c.end_date > $2::text::date
    WHERE p.landlord_id = $1
    GROUP BY p.id
)
SELECT apartment_id, occupied_days,
       ($3::text::date - $2::text::date) - occupied_days AS free_days,
       round(100.0 * occupied_days / ($3::text::date - $2::text::date), 2)::float8 AS occupancy_pct
FROM occupancy
ORDER BY apartment_id
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Occupancy]}
}

func durationsQuery() analyticsStatement {
	const sql = `SELECT c.rental_type, count(*) AS completed,
       round(avg(c.end_date - c.start_date), 2)::float8 AS avg_days,
       min(c.end_date - c.start_date)::bigint AS min_days,
       max(c.end_date - c.start_date)::bigint AS max_days
FROM v_rental_contracts c
WHERE c.landlord_id = $1 AND c.start_date >= $2::text::date AND c.start_date < $3::text::date
  AND c.status = 'COMPLETED'
  AND EXISTS (
      SELECT 1 FROM accruals a WHERE a.contract_id = c.contract_id AND a.status = 'OPEN'
  )
GROUP BY c.rental_type
ORDER BY c.rental_type
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Durations]}
}
