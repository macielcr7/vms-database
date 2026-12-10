CREATE TABLE IF NOT EXISTS identity_providers (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    provider_key VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    provider_type ENUM('oidc') NOT NULL DEFAULT 'oidc',
    issuer_url VARCHAR(255) NULL,
    status ENUM('active', 'inactive') NOT NULL DEFAULT 'active',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_identity_providers_status (status)
);

CREATE TABLE IF NOT EXISTS external_identities (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    identity_provider_id BIGINT UNSIGNED NOT NULL,
    user_id BIGINT UNSIGNED NOT NULL,
    external_subject VARCHAR(191) NOT NULL,
    external_email VARCHAR(100) NULL,
    external_name VARCHAR(100) NULL,
    last_login_at TIMESTAMP NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (identity_provider_id) REFERENCES identity_providers(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    UNIQUE KEY uniq_external_identities_provider_subject (identity_provider_id, external_subject),
    UNIQUE KEY uniq_external_identities_provider_user (identity_provider_id, user_id),
    INDEX idx_external_identities_user_id (user_id)
);
