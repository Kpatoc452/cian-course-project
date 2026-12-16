package postgres

import (
	"cian/internal/entity"
)

func funnelQuery() analyticsStatement {
	const sql = `SELECT l.id AS listing_id,
       count(*) FILTER (WHERE a.status = 'SUBMITTED') AS submitted,
       count(*) FILTER (WHERE a.status = 'ACCEPTED') AS accepted,
       count(*) FILTER (WHERE a.status = 'REJECTED') AS rejected,
       count(*) FILTER (WHERE a.status = 'WITHDRAWN') AS withdrawn,
       coalesce(round(100.0 * count(*) FILTER (WHERE a.status = 'ACCEPTED')
                      / nullif(count(a.application_id), 0), 2), 0)::float8 AS conversion_pct
FROM listings l
JOIN apartments p ON p.id = l.apartment_id
LEFT JOIN v_rental_applications a ON a.listing_id = l.id
    AND a.submitted_on >= $2::text::date AND a.submitted_on < $3::text::date
WHERE p.landlord_id = $1
GROUP BY l.id
ORDER BY listing_id
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Funnel]}
}

func cancellationsQuery() analyticsStatement {
	const sql = `SELECT rental_type, count(*) AS contracts,
       count(*) FILTER (WHERE status = 'CANCELLED') AS cancelled,
       round(100.0 * count(*) FILTER (WHERE status = 'CANCELLED') / count(*), 2)::float8 AS cancellation_pct
FROM v_rental_contracts
WHERE landlord_id = $1 AND start_date >= $2::text::date AND start_date < $3::text::date
GROUP BY rental_type
HAVING count(*) FILTER (WHERE status = 'CANCELLED') > 0
ORDER BY rental_type
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Cancellations]}
}

func demandQuery() analyticsStatement {
	const sql = `SELECT city, rental_type, count(*) AS applications, count(DISTINCT tenant_id) AS unique_tenants
FROM v_rental_applications
WHERE landlord_id = $1 AND submitted_on >= $2::text::date AND submitted_on < $3::text::date
GROUP BY city, rental_type
ORDER BY city, rental_type
LIMIT $4 OFFSET $5`
	return analyticsStatement{sql: sql, scan: scanAnalytics[entity.Demand]}
}
