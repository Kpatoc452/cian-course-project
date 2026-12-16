-- Account creation and this script share one transaction. Generated keys are
-- always obtained via joins, so a pre-existing administrator is harmless.
SET LOCAL TIME ZONE 'Europe/Moscow';

INSERT INTO apartments(landlord_id,city,address,rooms,area_m2,created_at)
SELECT u.id, (ARRAY['Москва','Казань','Сочи','Самара'])[1+(n-1)%4],
       'ул. Садовая, д. '||(1+n/12)||', кв. '||n, 1+n%3, 32+15*(n%3)+n%9,
       '2025-11-02 10:00+03'
FROM generate_series(1,44) n
JOIN users u ON u.email='owner-'||(1+(n-1)%4)||'@example.test'
ORDER BY n;

CREATE TEMP TABLE demo_units ON COMMIT DROP AS
SELECT p.id, p.rooms, row_number() OVER (ORDER BY p.id)::int AS n
FROM apartments p JOIN users u ON u.id=p.landlord_id
WHERE u.email ~ '^owner-[1-4]@example[.]test$';

INSERT INTO listings(apartment_id,rental_type,rate_kopecks,status,created_at)
SELECT id, CASE WHEN n%5=0 THEN 'LONG_TERM' ELSE 'SHORT_TERM' END,
       CASE WHEN n%5=0 THEN 3000000+rooms*500000 ELSE 180000+rooms*60000 END,
       CASE WHEN n>40 THEN 'DRAFT' WHEN n IN (9,18,27,36) THEN 'ARCHIVED' ELSE 'PUBLISHED' END,
       '2025-11-03 10:00+03'
FROM demo_units ORDER BY n;

-- 12 application slots per advertised unit. Long stays include February.
WITH slots AS (
 SELECT l.id,l.rental_type,l.rate_kopecks,l.status,u.n,m,
        make_date(2026,m,1)+CASE WHEN l.rental_type='LONG_TERM' THEN 0 ELSE u.n%7 END AS d
 FROM demo_units u JOIN listings l ON l.apartment_id=u.id
 CROSS JOIN generate_series(1,12) m WHERE l.status<>'DRAFT'
)
INSERT INTO applications(listing_id,tenant_id,start_date,end_date,rate_kopecks,status,created_at)
SELECT s.id,t.id,d,
       CASE WHEN rental_type='LONG_TERM' THEN (d+interval '1 month')::date
            ELSE d+1+(n+m)%8 END,
       CASE WHEN m<=3 THEN rate_kopecks*9/10 ELSE rate_kopecks END,
       CASE WHEN m=12 AND s.status='PUBLISHED' THEN 'SUBMITTED'
            WHEN m IN (4,12) THEN 'REJECTED' WHEN m=7 THEN 'WITHDRAWN'
            ELSE 'ACCEPTED' END,
       d-10+time '09:00'
FROM slots s JOIN users t ON t.email='tenant-'||(1+(n*11+m*7)%60)||'@example.test'
ORDER BY n,m;

INSERT INTO contracts(application_id,apartment_id,start_date,end_date,status,created_at)
SELECT a.id,u.id,a.start_date,a.end_date,
       CASE extract(month FROM a.start_date) WHEN 3 THEN 'CANCELLED'
            WHEN 10 THEN 'CONFIRMED' WHEN 11 THEN 'CONFIRMED' ELSE 'COMPLETED' END,
       a.created_at+interval '2 hours'
FROM demo_units u JOIN listings l ON l.apartment_id=u.id
JOIN applications a ON a.listing_id=l.id
WHERE a.status='ACCEPTED' ORDER BY a.id;

INSERT INTO accruals(contract_id,start_date,end_date,amount_kopecks,status,created_at)
SELECT c.id,c.start_date,c.end_date,
       a.rate_kopecks*CASE WHEN l.rental_type='LONG_TERM' THEN 1 ELSE c.end_date-c.start_date END,
       CASE WHEN c.status='CANCELLED' THEN 'VOID' ELSE 'OPEN' END,c.created_at
FROM demo_units u JOIN contracts c ON c.apartment_id=u.id
JOIN applications a ON a.id=c.application_id JOIN listings l ON l.id=a.listing_id
ORDER BY c.id;

WITH receipts AS (
 INSERT INTO payments(contract_id,amount_kopecks,method,reference,created_at)
 SELECT c.id, CASE WHEN c.status='COMPLETED' THEN a.amount_kopecks ELSE a.amount_kopecks/2 END,
        CASE WHEN u.n%3=0 THEN 'CASH' ELSE 'BANK_TRANSFER' END,
        'demo-'||u.n||'-'||c.start_date, c.start_date+time '12:00'
 FROM demo_units u JOIN contracts c ON c.apartment_id=u.id
 JOIN accruals a ON a.contract_id=c.id
 WHERE a.status='OPEN' AND extract(month FROM c.start_date)<>11
 ORDER BY c.id RETURNING id,reference
)
INSERT INTO payment_keys(idempotency_key,payment_id)
SELECT reference,id FROM receipts;

INSERT INTO reviews(contract_id,rating,comment,created_at)
SELECT c.id, CASE WHEN u.n%3=0 THEN 4 ELSE 5 END,
       CASE WHEN u.n%3=0 THEN 'Удобное расположение, вечером слышна улица.'
            ELSE 'Чистая квартира, заселение прошло вовремя.' END,
       c.end_date+time '17:00'
FROM demo_units u JOIN contracts c ON c.apartment_id=u.id
WHERE c.status='COMPLETED' AND extract(month FROM c.start_date)=2;

REFRESH MATERIALIZED VIEW mv_daily_payments;
