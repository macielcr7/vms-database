ALTER TABLE identity_providers
    ADD COLUMN allow_email_linking TINYINT(1) NOT NULL DEFAULT 1 AFTER scopes;
