ALTER TABLE identity_providers
    ADD COLUMN client_id VARCHAR(191) NULL AFTER issuer_url,
    ADD COLUMN client_secret TEXT NULL AFTER client_id,
    ADD COLUMN redirect_url VARCHAR(255) NULL AFTER client_secret,
    ADD COLUMN scopes TEXT NULL AFTER redirect_url;
