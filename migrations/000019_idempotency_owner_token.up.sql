ALTER TABLE idempotency_keys
    ADD COLUMN owner_token VARCHAR(128) NULL AFTER request_hash;
