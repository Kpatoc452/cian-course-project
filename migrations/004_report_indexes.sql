CREATE INDEX applications_submitted_listing_idx
    ON applications (((created_at AT TIME ZONE 'Europe/Moscow')::date), listing_id)
    INCLUDE (status, tenant_id);

CREATE INDEX contracts_start_apartment_idx
    ON contracts (start_date, apartment_id) INCLUDE (application_id, status);
