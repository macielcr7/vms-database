DELETE rp
FROM role_permissions rp
INNER JOIN permissions p ON p.id = rp.permission_id
WHERE p.permission = 'evidence.read';

DELETE FROM permissions
WHERE permission = 'evidence.read';
