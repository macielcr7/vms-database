INSERT IGNORE INTO permissions (permission, description) VALUES
('dashboard.read', 'View dashboard summary'),
('alerts.read', 'View system alerts'),
('alerts.write', 'Acknowledge or resolve system alerts'),
('live_wall.read', 'View live wall'),
('live.manage', 'Start, heartbeat, recover and stop live streams'),
('replays.read', 'View replays'),
('replays.write', 'Create or recover replays'),
('auth_activity.read', 'View access activity logs'),
('alerting_config.read', 'View alerting maintenance configuration'),
('alerting_config.write', 'Update alerting maintenance configuration'),
('access_control.read', 'View roles, permissions and role bindings'),
('access_control.write', 'Create or update roles, permissions and role bindings'),
('access_control.delete', 'Delete roles, permissions and role bindings'),
('engine_routing.read', 'View engine routing drain state'),
('engine_routing.write', 'Manage engine routing drain state');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN (
  'dashboard.read',
  'alerts.read',
  'alerts.write',
  'live_wall.read',
  'live.manage',
  'replays.read',
  'replays.write',
  'auth_activity.read',
  'alerting_config.read',
  'alerting_config.write',
  'access_control.read',
  'access_control.write',
  'access_control.delete',
  'engine_routing.read',
  'engine_routing.write'
);

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 2, id, NULL
FROM permissions
WHERE permission IN (
  'dashboard.read',
  'alerts.read',
  'alerts.write',
  'live_wall.read',
  'live.manage',
  'replays.read',
  'replays.write'
);

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 3, id, NULL
FROM permissions
WHERE permission IN (
  'dashboard.read',
  'alerts.read',
  'replays.read'
);
