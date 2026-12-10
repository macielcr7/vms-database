ALTER TABLE identity_providers
    ADD COLUMN allowed_email_domains TEXT NULL AFTER allow_email_linking;
