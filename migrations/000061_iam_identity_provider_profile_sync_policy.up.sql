ALTER TABLE identity_providers
    ADD COLUMN sync_email TINYINT(1) NOT NULL DEFAULT 0 AFTER required_claims_json,
    ADD COLUMN sync_full_name TINYINT(1) NOT NULL DEFAULT 0 AFTER sync_email,
    ADD COLUMN sync_role TINYINT(1) NOT NULL DEFAULT 1 AFTER sync_full_name,
    ADD COLUMN department_claim_key VARCHAR(100) NULL AFTER sync_role;
