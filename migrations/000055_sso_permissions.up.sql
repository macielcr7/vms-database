INSERT IGNORE INTO permissions (permission, description) VALUES
('sso.read', 'View SSO providers and external identity bindings'),
('sso.write', 'Manage SSO provider metadata');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN ('sso.read', 'sso.write');
