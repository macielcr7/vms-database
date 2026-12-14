ALTER TABLE identity_providers
    ADD COLUMN metadata_only BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN last_test_at TIMESTAMP(6) NULL,
    ADD COLUMN last_test_success BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN last_test_message VARCHAR(500) NULL,
    ADD COLUMN client_secret_key_id VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER client_secret,
    MODIFY COLUMN client_secret MEDIUMTEXT NULL,
    MODIFY COLUMN updated_at TIMESTAMP(6) NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6);

UPDATE identity_providers
SET metadata_only = TRUE, updated_at = updated_at
WHERE COALESCE(client_id, '') = ''
  AND COALESCE(client_secret, '') = ''
  AND COALESCE(redirect_url, '') = '';

ALTER TABLE external_identities
    MODIFY COLUMN external_subject VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin NOT NULL,
    MODIFY COLUMN last_login_at TIMESTAMP(6) NULL;
