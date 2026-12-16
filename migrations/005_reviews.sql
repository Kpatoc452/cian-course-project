-- The author is determined by the contract's application.
CREATE TABLE reviews (
    contract_id bigint PRIMARY KEY REFERENCES contracts(id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    rating smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    comment text NOT NULL CHECK (char_length(comment) BETWEEN 1 AND 2000 AND comment ~ '[^[:space:]]'),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION check_review_contract() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM 1 FROM contracts WHERE id = NEW.contract_id AND status = 'COMPLETED' FOR SHARE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'A review requires a completed contract' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER reviews_check_contract BEFORE INSERT OR UPDATE OF contract_id ON reviews
    FOR EACH ROW EXECUTE FUNCTION check_review_contract();

CREATE FUNCTION protect_completed_contract() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.status = 'COMPLETED' AND NEW IS DISTINCT FROM OLD THEN
        RAISE EXCEPTION 'A completed contract is final' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER contracts_final BEFORE UPDATE ON contracts
    FOR EACH ROW EXECUTE FUNCTION protect_completed_contract();

-- Row images are recorded even when the change did not originate in the API.
CREATE FUNCTION audit_rental_row() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    before_row jsonb := to_jsonb(OLD);
    after_row jsonb := to_jsonb(NEW);
BEGIN
    INSERT INTO audit_events(action, entity_type, entity_id, details, created_at)
    VALUES (TG_OP, TG_ARGV[0], (coalesce(after_row,before_row)->>TG_ARGV[1])::bigint,
            jsonb_build_object('old',before_row,'new',after_row), clock_timestamp());
    RETURN NULL;
END;
$$;
CREATE TRIGGER applications_history AFTER INSERT OR UPDATE OR DELETE ON applications
    FOR EACH ROW EXECUTE FUNCTION audit_rental_row('application','id');
CREATE TRIGGER contracts_history AFTER INSERT OR UPDATE OR DELETE ON contracts
    FOR EACH ROW EXECUTE FUNCTION audit_rental_row('contract','id');
CREATE TRIGGER reviews_history AFTER INSERT OR UPDATE OR DELETE ON reviews
    FOR EACH ROW EXECUTE FUNCTION audit_rental_row('review','contract_id');

-- FIFO allocation from the cumulative amount due through this installment.
CREATE FUNCTION allocated_payment(amount numeric, cumulative numeric, received numeric)
RETURNS bigint LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT least(amount, greatest(0, received - (cumulative - amount)))::bigint
$$;

CREATE FUNCTION overdue_amount(due numeric, received numeric)
RETURNS bigint LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT greatest(due - received, 0)::bigint
$$;
