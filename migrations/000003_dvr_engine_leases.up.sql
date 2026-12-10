CREATE TABLE dvr_engine_leases (
    dvr_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    owner_engine_id VARCHAR(128) NOT NULL,
    owner_addr VARCHAR(255) NOT NULL,
    lease_expires_at DATETIME(6) NOT NULL,
    fencing_token BIGINT UNSIGNED NOT NULL,
    last_renewed_at DATETIME(6) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),

    CONSTRAINT fk_dvr_engine_leases_dvr FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    INDEX idx_dvr_engine_leases_owner_engine_id (owner_engine_id),
    INDEX idx_dvr_engine_leases_lease_expires_at (lease_expires_at)
);
