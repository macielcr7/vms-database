INSERT IGNORE INTO permissions (permission, description) VALUES
('system_webhooks.read', 'View webhook endpoints and delivery history'),
('system_webhooks.write', 'Manage webhook endpoints');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN ('system_webhooks.read', 'system_webhooks.write');
