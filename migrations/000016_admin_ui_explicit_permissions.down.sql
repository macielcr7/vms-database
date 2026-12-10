DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id
  FROM (
    SELECT id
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
    )
  ) AS seeded_permissions
);

DELETE FROM permissions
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
