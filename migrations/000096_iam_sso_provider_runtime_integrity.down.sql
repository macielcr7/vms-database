-- Restore a pre-migration backup before rolling back encrypted client secrets or newer subjects.
ALTER TABLE external_identities
    MODIFY COLUMN external_subject VARCHAR(191) NOT NULL,
    MODIFY COLUMN last_login_at TIMESTAMP NULL;

ALTER TABLE identity_providers
    DROP COLUMN metadata_only,
    DROP COLUMN last_test_at,
    DROP COLUMN last_test_success,
    DROP COLUMN last_test_message,
    DROP COLUMN client_secret_key_id,
    MODIFY COLUMN client_secret TEXT NULL,
    MODIFY COLUMN updated_at TIMESTAMP NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP;
