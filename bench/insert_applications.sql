-- SQL-level write probe, rolled back after every execution.
INSERT INTO applications(listing_id,tenant_id,start_date,end_date,rate_kopecks,created_at)
SELECT id, 201 + id, date '2027-06-01', date '2027-06-08', rate_kopecks,
       timestamptz '2027-05-01 10:00+03'
FROM listings ORDER BY id LIMIT 500;
