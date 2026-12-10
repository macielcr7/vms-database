ALTER TABLE identity_providers
    DROP COLUMN scopes,
    DROP COLUMN redirect_url,
    DROP COLUMN client_secret,
    DROP COLUMN client_id;
