CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (
        email = lower(btrim(email)) AND char_length(email) BETWEEN 1 AND 254
    ),
    password_hash text NOT NULL CHECK (password_hash <> ''),
    full_name text NOT NULL CHECK (btrim(full_name) <> '' AND char_length(full_name) <= 200),
    role text NOT NULL CHECK (role IN ('ADMIN', 'LANDLORD', 'TENANT')),
    blocked boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    user_id bigint NOT NULL REFERENCES users(id),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expiry_idx ON sessions (expires_at);

CREATE TABLE apartments (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    landlord_id bigint NOT NULL REFERENCES users(id),
    city text NOT NULL CHECK (btrim(city) <> '' AND char_length(city) <= 100),
    address text NOT NULL CHECK (btrim(address) <> '' AND char_length(address) <= 300),
    rooms integer NOT NULL CHECK (rooms BETWEEN 1 AND 100),
    area_m2 integer NOT NULL CHECK (area_m2 BETWEEN 1 AND 10000),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 4000),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX apartments_landlord_idx ON apartments (landlord_id, id);
CREATE INDEX apartments_city_rooms_idx ON apartments (lower(city), rooms);

CREATE TABLE listings (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    apartment_id bigint NOT NULL REFERENCES apartments(id),
    rental_type text NOT NULL CHECK (rental_type IN ('SHORT_TERM', 'LONG_TERM')),
    rate_kopecks bigint NOT NULL CHECK (rate_kopecks BETWEEN 1 AND 1000000000000),
    status text NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PUBLISHED', 'ARCHIVED')),
    created_at timestamptz NOT NULL DEFAULT now(),
    -- One prorated day must round to at least one kopeck even in a 31-day month.
    CHECK (rental_type <> 'LONG_TERM' OR rate_kopecks >= 16)
);
CREATE INDEX listings_apartment_idx ON listings (apartment_id, id);
CREATE UNIQUE INDEX listings_one_published_idx ON listings (apartment_id, rental_type)
    WHERE status = 'PUBLISHED';
CREATE INDEX listings_search_idx ON listings (rental_type, rate_kopecks)
    WHERE status = 'PUBLISHED';

CREATE TABLE applications (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    listing_id bigint NOT NULL REFERENCES listings(id),
    tenant_id bigint NOT NULL REFERENCES users(id),
    start_date date NOT NULL,
    end_date date NOT NULL,
    rate_kopecks bigint NOT NULL CHECK (rate_kopecks BETWEEN 1 AND 1000000000000),
    status text NOT NULL DEFAULT 'SUBMITTED'
        CHECK (status IN ('SUBMITTED', 'WITHDRAWN', 'REJECTED', 'ACCEPTED')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (isfinite(start_date) AND isfinite(end_date) AND end_date - start_date BETWEEN 1 AND 3660)
);
CREATE INDEX applications_tenant_idx ON applications (tenant_id, id);
CREATE INDEX applications_listing_idx ON applications (listing_id, id);

CREATE TABLE contracts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    application_id bigint NOT NULL UNIQUE REFERENCES applications(id),
    apartment_id bigint NOT NULL REFERENCES apartments(id),
    start_date date NOT NULL,
    end_date date NOT NULL,
    status text NOT NULL DEFAULT 'CONFIRMED'
        CHECK (status IN ('CONFIRMED', 'CANCELLED', 'COMPLETED')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (isfinite(start_date) AND isfinite(end_date) AND start_date < end_date),
    CONSTRAINT contracts_no_overlap EXCLUDE USING gist (
        apartment_id WITH =, daterange(start_date, end_date, '[)') WITH &&
    ) WHERE (status <> 'CANCELLED')
);
CREATE INDEX contracts_apartment_idx ON contracts (apartment_id, id);

-- Only an accepted application can supply the apartment and the reserved period.
CREATE FUNCTION check_contract_terms() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM applications a JOIN listings l ON l.id = a.listing_id
        WHERE a.id = NEW.application_id AND a.status = 'ACCEPTED'
          AND l.apartment_id = NEW.apartment_id
          AND a.start_date = NEW.start_date AND a.end_date = NEW.end_date
    ) THEN
        RAISE EXCEPTION 'Contract terms must match the accepted application' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER contracts_check_terms
    BEFORE INSERT OR UPDATE OF application_id, apartment_id, start_date, end_date ON contracts
    FOR EACH ROW EXECUTE FUNCTION check_contract_terms();

CREATE TABLE accruals (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    contract_id bigint NOT NULL REFERENCES contracts(id),
    start_date date NOT NULL,
    end_date date NOT NULL,
    amount_kopecks bigint NOT NULL CHECK (amount_kopecks BETWEEN 1 AND 4000000000000000),
    status text NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'VOID')),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (isfinite(start_date) AND isfinite(end_date) AND start_date < end_date),
    CONSTRAINT accruals_no_overlap EXCLUDE USING gist (
        contract_id WITH =, daterange(start_date, end_date, '[)') WITH &&
    )
);
CREATE INDEX accruals_schedule_idx ON accruals (contract_id, start_date);

CREATE TABLE payments (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    contract_id bigint NOT NULL REFERENCES contracts(id),
    amount_kopecks bigint NOT NULL CHECK (amount_kopecks BETWEEN 1 AND 4000000000000000),
    method text NOT NULL CHECK (method IN ('BANK_TRANSFER', 'CASH')),
    reference text NOT NULL CHECK (btrim(reference) <> '' AND char_length(reference) <= 128),
    idempotency_key text NOT NULL UNIQUE CHECK (
        btrim(idempotency_key) <> '' AND char_length(idempotency_key) <= 128
    ),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (contract_id, method, reference)
);
CREATE INDEX payments_contract_idx ON payments (contract_id, id);

CREATE TABLE audit_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id bigint REFERENCES users(id),
    action text NOT NULL CHECK (btrim(action) <> ''),
    entity_type text NOT NULL CHECK (btrim(entity_type) <> ''),
    entity_id bigint CHECK (entity_id IS NOT NULL OR entity_type = 'request'),
    details jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(details) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_events_actor_idx ON audit_events (actor_id, id);
CREATE INDEX audit_events_entity_idx ON audit_events (entity_type, entity_id, id);
