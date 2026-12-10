ALTER TABLE users
    DROP FOREIGN KEY fk_users_condominium,
    DROP INDEX idx_users_condominium_id,
    DROP COLUMN condominium_id;

ALTER TABLE dvrs
    DROP FOREIGN KEY fk_dvrs_condominium,
    DROP INDEX idx_dvrs_condominium_id,
    DROP COLUMN condominium_id;

DROP TABLE IF EXISTS condominiums;
