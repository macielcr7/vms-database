DELETE rp
FROM role_permissions rp
INNER JOIN permissions p ON p.id = rp.permission_id
WHERE p.permission IN ('sso.read', 'sso.write');

DELETE FROM permissions
WHERE permission IN ('sso.read', 'sso.write');
