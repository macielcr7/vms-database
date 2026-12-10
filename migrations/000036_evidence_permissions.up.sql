INSERT IGNORE INTO permissions (permission, description) VALUES
('evidence.read', 'View persisted evidence artifacts');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 2, id, NULL
FROM permissions
WHERE permission IN ('evidence.read');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 3, id, NULL
FROM permissions
WHERE permission IN ('evidence.read');
