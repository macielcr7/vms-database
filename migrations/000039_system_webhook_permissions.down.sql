DELETE rp
FROM role_permissions rp
INNER JOIN permissions p ON p.id = rp.permission_id
WHERE p.permission IN ('system_webhooks.read', 'system_webhooks.write');

DELETE FROM permissions
WHERE permission IN ('system_webhooks.read', 'system_webhooks.write');
