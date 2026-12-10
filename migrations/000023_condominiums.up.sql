CREATE TABLE IF NOT EXISTS condominiums (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    document VARCHAR(30) NULL,
    address VARCHAR(255) NULL,
    status ENUM('active', 'inactive') DEFAULT 'active',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_condominiums_name (name),
    INDEX idx_condominiums_document (document),
    INDEX idx_condominiums_status (status)
);

ALTER TABLE users
    ADD COLUMN condominium_id BIGINT UNSIGNED NULL AFTER role_id,
    ADD CONSTRAINT fk_users_condominium
        FOREIGN KEY (condominium_id) REFERENCES condominiums(id) ON DELETE RESTRICT,
    ADD INDEX idx_users_condominium_id (condominium_id);

ALTER TABLE dvrs
    ADD COLUMN condominium_id BIGINT UNSIGNED NULL AFTER description,
    ADD CONSTRAINT fk_dvrs_condominium
        FOREIGN KEY (condominium_id) REFERENCES condominiums(id) ON DELETE RESTRICT,
    ADD INDEX idx_dvrs_condominium_id (condominium_id);
