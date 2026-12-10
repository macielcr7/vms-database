DELETE rp
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE p.permission IN (
  'camera_groups.read',
  'camera_groups.write'
);

DELETE FROM permissions
WHERE permission IN (
  'camera_groups.read',
  'camera_groups.write'
);

DROP TABLE IF EXISTS camera_groups;
