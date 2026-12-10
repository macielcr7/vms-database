ALTER TABLE identity_providers
    ADD COLUMN required_claims_json TEXT NULL AFTER allowed_email_domains;
