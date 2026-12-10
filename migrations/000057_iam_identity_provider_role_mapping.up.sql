ALTER TABLE identity_providers
    ADD COLUMN role_claim_key VARCHAR(100) NULL AFTER scopes,
    ADD COLUMN default_role_id BIGINT UNSIGNED NULL AFTER role_claim_key,
    ADD COLUMN role_mapping_json JSON NULL AFTER default_role_id;
