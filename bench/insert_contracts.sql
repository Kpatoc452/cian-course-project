-- The accepted applications are prepared in the same disposable transaction.
INSERT INTO contracts(application_id,apartment_id,start_date,end_date,created_at)
SELECT a.id,l.apartment_id,a.start_date,a.end_date,a.created_at + interval '1 hour'
FROM applications a JOIN listings l ON l.id=a.listing_id
WHERE a.id < 0;
