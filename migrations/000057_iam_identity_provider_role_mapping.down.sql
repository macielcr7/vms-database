ALTER TABLE identity_providers
    DROP COLUMN role_mapping_json,
    DROP COLUMN default_role_id,
    DROP COLUMN role_claim_key;
