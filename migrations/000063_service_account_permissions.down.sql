DELETE rp
FROM role_permissions rp
INNER JOIN permissions p ON p.id = rp.permission_id
WHERE p.permission IN ('service_accounts.read', 'service_accounts.write', 'service_accounts.delete');

DELETE FROM permissions
WHERE permission IN ('service_accounts.read', 'service_accounts.write', 'service_accounts.delete');
