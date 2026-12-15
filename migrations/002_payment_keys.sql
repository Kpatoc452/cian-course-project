-- Keep the backfill and column removal atomic with respect to payment writes.
LOCK TABLE payments IN ACCESS EXCLUSIVE MODE;

CREATE TABLE payment_keys (
    idempotency_key text PRIMARY KEY CHECK (
        btrim(idempotency_key) <> '' AND char_length(idempotency_key) <= 128
    ),
    payment_id bigint NOT NULL REFERENCES payments(id)
);
CREATE INDEX payment_keys_payment_idx ON payment_keys (payment_id);

INSERT INTO payment_keys (idempotency_key, payment_id)
SELECT idempotency_key, id FROM payments;

ALTER TABLE payments DROP COLUMN idempotency_key;
