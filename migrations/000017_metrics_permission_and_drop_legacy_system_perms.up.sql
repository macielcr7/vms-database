INSERT IGNORE INTO permissions (permission, description) VALUES
('metrics.read', 'View gateway metrics');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission = 'metrics.read';

DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id
  FROM (
    SELECT id
    FROM permissions
    WHERE permission IN ('system.settings', 'system.monitoring')
  ) AS legacy_permissions
);

DELETE FROM permissions
WHERE permission IN ('system.settings', 'system.monitoring');
