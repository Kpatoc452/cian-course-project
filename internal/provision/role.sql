DO $$
DECLARE
    app text := current_setting('cian.app_role');
    marker text := 'cian runtime for ' || current_database();
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext(app));
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = app) THEN
        EXECUTE format('CREATE ROLE %I LOGIN NOINHERIT', app);
        EXECUTE format('COMMENT ON ROLE %I IS %L', app, marker);
    ELSIF NOT EXISTS (
        SELECT FROM pg_roles r WHERE rolname = app
          AND shobj_description(r.oid, 'pg_authid') = marker
          AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
          AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member = r.oid)
    ) THEN
        RAISE EXCEPTION 'Refusing to modify unmanaged or privileged role %', app;
    END IF;
    EXECUTE format('ALTER ROLE %I PASSWORD %L', app, current_setting('cian.app_password'));
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), app);
END
$$;

GRANT USAGE ON SCHEMA public TO @app;
GRANT SELECT, INSERT ON users, sessions, apartments, listings, applications,
    contracts, accruals, payments, payment_keys, audit_events, reviews TO @app;
GRANT UPDATE (blocked) ON users TO @app;
GRANT UPDATE (city, address, rooms, area_m2, description) ON apartments TO @app;
GRANT UPDATE (rate_kopecks, status) ON listings TO @app;
GRANT UPDATE (status) ON applications, contracts, accruals TO @app;
GRANT UPDATE (rating, comment) ON reviews TO @app;
GRANT DELETE ON sessions, apartments, listings, reviews TO @app;
GRANT SELECT ON v_rental_applications, v_rental_contracts TO @app;
GRANT SELECT, MAINTAIN ON mv_daily_payments TO @app;
REVOKE EXECUTE ON FUNCTION allocated_payment(numeric,numeric,numeric), overdue_amount(numeric,numeric) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION allocated_payment(numeric,numeric,numeric), overdue_amount(numeric,numeric) TO @app;
