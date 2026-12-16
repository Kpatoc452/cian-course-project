-- Disposable database, schema 001–003. Capacity scales by blocks of 2,000 flats.
-- Each block has 200 owners, 10,000 tenants and 180,000 applications.
INSERT INTO users(email, password_hash, full_name, role)
SELECT 'owner-'||n||'@example.test', 'disabled', 'Арендодатель '||n, 'LANDLORD'
FROM generate_series(1, 200) n;

INSERT INTO users(email, password_hash, full_name, role)
SELECT 'tenant-'||n||'@example.test', 'disabled', 'Арендатор '||n, 'TENANT'
FROM generate_series(1, 10000) n;

INSERT INTO apartments(landlord_id, city, address, rooms, area_m2)
SELECT CASE WHEN n % 10 = 0 THEN 1 ELSE 2 + n % 199 END,
       (ARRAY['Москва','Казань','Омск','Тула','Сочи'])[1 + (n / 7) % 5],
       'ул. Садовая, д. '||(1 + n / 50)||', кв. '||(1 + n % 50),
       1 + n % 4, 33 + (n % 4) * 15 + n % 11
FROM generate_series(1, 2000 * current_setting('bench.scale')::int) n;

INSERT INTO listings(apartment_id, rental_type, rate_kopecks, status, created_at)
SELECT id, CASE WHEN id % 7 = 0 THEN 'LONG_TERM' ELSE 'SHORT_TERM' END,
       CASE WHEN id % 7 = 0 THEN 3000000 + rooms * 500000 ELSE 200000 + rooms * 50000 END,
       'PUBLISHED', '2022-01-01 10:00+03'
FROM apartments ORDER BY id;

-- Round-robin insertion by period; each long stay is one full calendar month.
WITH slots AS (
    SELECT l.*, k, (l.id * 31 + k * 17) % 100 AS bucket,
           CASE WHEN l.rental_type='LONG_TERM'
                THEN (date '2022-02-01' + (k / 2) * interval '1 month')::date
                ELSE date '2022-02-01' + 16 * k + (l.id % 13)::int END AS d
    FROM listings l CROSS JOIN generate_series(0,89) k
)
INSERT INTO applications(listing_id,tenant_id,start_date,end_date,rate_kopecks,status,created_at)
SELECT id, 201 + (id * 719 + k * 131) % 10000, d,
       CASE WHEN rental_type='LONG_TERM' THEN (d + interval '1 month')::date
            ELSE d + 2 + (bucket % 10)::int END, rate_kopecks,
       CASE WHEN rental_type='LONG_TERM' AND k % 2 = 1 THEN 'REJECTED'
            WHEN bucket < 68 THEN 'ACCEPTED'
            WHEN bucket < 85 THEN 'REJECTED' ELSE 'WITHDRAWN' END,
       (d - (2 + bucket % 14)::int + time '09:00' + (id % 12) * interval '1 hour') AT TIME ZONE 'Europe/Moscow'
FROM slots ORDER BY k, id;

INSERT INTO contracts(application_id,apartment_id,start_date,end_date,status,created_at)
SELECT a.id,l.apartment_id,a.start_date,a.end_date,
       CASE WHEN (a.id + a.tenant_id / 7) % 11 = 0 THEN 'CANCELLED'
            WHEN (a.id + a.tenant_id / 7) % 5 = 0 THEN 'CONFIRMED' ELSE 'COMPLETED' END,
       a.created_at + interval '1 hour'
FROM applications a JOIN listings l ON l.id=a.listing_id
WHERE a.status='ACCEPTED' ORDER BY a.id;

INSERT INTO accruals(contract_id,start_date,end_date,amount_kopecks,status,created_at)
SELECT c.id,c.start_date,c.end_date,
       a.rate_kopecks * CASE WHEN l.rental_type='LONG_TERM' THEN 1 ELSE c.end_date-c.start_date END,
       CASE WHEN c.status='CANCELLED' THEN 'VOID' ELSE 'OPEN' END,c.created_at
FROM contracts c JOIN applications a ON a.id=c.application_id JOIN listings l ON l.id=a.listing_id
ORDER BY c.id;

INSERT INTO payments(contract_id,amount_kopecks,method,reference,created_at)
SELECT c.id, CASE WHEN c.status='COMPLETED' THEN a.amount_kopecks ELSE a.amount_kopecks / 2 END,
       CASE WHEN c.id % 4 = 0 THEN 'CASH' ELSE 'BANK_TRANSFER' END,
       'receipt-'||c.id, (c.start_date + time '12:00') AT TIME ZONE 'Europe/Moscow'
FROM contracts c JOIN accruals a ON a.contract_id=c.id
WHERE c.status <> 'CANCELLED' ORDER BY c.id;

INSERT INTO payment_keys(idempotency_key,payment_id)
SELECT 'payment-'||id,id FROM payments;

REFRESH MATERIALIZED VIEW mv_daily_payments;
