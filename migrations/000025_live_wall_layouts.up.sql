CREATE TABLE IF NOT EXISTS live_wall_layouts (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    owner_user_id BIGINT UNSIGNED NOT NULL,
    shared_role_id BIGINT UNSIGNED NULL,
    dvr_id BIGINT UNSIGNED NOT NULL,
    grid_preset ENUM('auto', '1x1', '2x2', '3x3', '4x4') NOT NULL DEFAULT 'auto',
    camera_ids_json JSON NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (shared_role_id) REFERENCES roles(id) ON DELETE SET NULL,
    FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    UNIQUE KEY uniq_live_wall_layout_owner_name (owner_user_id, name),
    INDEX idx_live_wall_layouts_owner_user_id (owner_user_id),
    INDEX idx_live_wall_layouts_shared_role_id (shared_role_id),
    INDEX idx_live_wall_layouts_dvr_id (dvr_id)
);

INSERT IGNORE INTO permissions (permission, description) VALUES
('live_wall.write', 'Create, update and delete live wall layouts');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN (
  'live_wall.write'
);

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 2, id, NULL
FROM permissions
WHERE permission IN (
  'live_wall.write'
);
