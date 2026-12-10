CREATE TABLE IF NOT EXISTS camera_groups (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    owner_user_id BIGINT UNSIGNED NOT NULL,
    shared_role_id BIGINT UNSIGNED NULL,
    dvr_id BIGINT UNSIGNED NOT NULL,
    camera_ids_json JSON NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE CASCADE,
    FOREIGN KEY (shared_role_id) REFERENCES roles(id) ON DELETE SET NULL,
    FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    UNIQUE KEY uniq_camera_groups_owner_name (owner_user_id, name),
    INDEX idx_camera_groups_owner_user_id (owner_user_id),
    INDEX idx_camera_groups_shared_role_id (shared_role_id),
    INDEX idx_camera_groups_dvr_id (dvr_id)
);

INSERT IGNORE INTO permissions (permission, description) VALUES
('camera_groups.read', 'List camera groups'),
('camera_groups.write', 'Create, update and delete camera groups');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN (
  'camera_groups.read',
  'camera_groups.write'
);

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 2, id, NULL
FROM permissions
WHERE permission IN (
  'camera_groups.read',
  'camera_groups.write'
);
