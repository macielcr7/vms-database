INSERT IGNORE INTO permissions (permission, description) VALUES
('service_accounts.read', 'View service accounts'),
('service_accounts.write', 'Create or edit service accounts'),
('service_accounts.delete', 'Delete service accounts');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 2, id, NULL
FROM permissions
WHERE permission IN ('service_accounts.read', 'service_accounts.write', 'service_accounts.delete');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 3, id, NULL
FROM permissions
WHERE permission IN ('service_accounts.read');
