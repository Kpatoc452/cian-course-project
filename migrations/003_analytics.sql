CREATE VIEW v_rental_applications AS
SELECT a.id AS application_id, a.listing_id, a.tenant_id, a.status,
       (a.created_at AT TIME ZONE 'Europe/Moscow')::date AS submitted_on,
       l.rental_type, l.apartment_id, p.landlord_id, p.city
FROM applications a
JOIN listings l ON l.id = a.listing_id
JOIN apartments p ON p.id = l.apartment_id;

-- Each row describes exactly one contract, regardless of its payment schedule.
CREATE VIEW v_rental_contracts AS
SELECT c.id AS contract_id, c.apartment_id, c.application_id,
       c.start_date, c.end_date, c.status, p.landlord_id, l.rental_type
FROM contracts c
JOIN apartments p ON p.id = c.apartment_id
JOIN applications a ON a.id = c.application_id
JOIN listings l ON l.id = a.listing_id;

-- Day-level totals allow a period to start or end in the middle of a month.
CREATE MATERIALIZED VIEW mv_daily_payments AS
SELECT p.landlord_id, c.apartment_id,
       (pay.created_at AT TIME ZONE 'Europe/Moscow')::date AS payment_day,
       pay.method, count(*) AS payment_count, sum(pay.amount_kopecks)::bigint AS paid_kopecks
FROM payments pay
JOIN contracts c ON c.id = pay.contract_id
JOIN apartments p ON p.id = c.apartment_id
GROUP BY p.landlord_id, c.apartment_id, payment_day, pay.method
WITH DATA;

CREATE UNIQUE INDEX mv_daily_payments_day_idx
    ON mv_daily_payments (landlord_id, payment_day, method, apartment_id);
