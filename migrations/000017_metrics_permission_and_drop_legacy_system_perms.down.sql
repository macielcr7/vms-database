INSERT IGNORE INTO permissions (permission, description) VALUES
('system.settings', 'Manage system settings'),
('system.monitoring', 'Access monitoring dashboards');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN ('system.settings', 'system.monitoring');

DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id
  FROM (
    SELECT id
    FROM permissions
    WHERE permission = 'metrics.read'
  ) AS metrics_permission
);

DELETE FROM permissions
WHERE permission = 'metrics.read';
