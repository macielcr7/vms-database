INSERT IGNORE INTO permissions (permission, description) VALUES
('condominiums.read', 'View condominiums'),
('condominiums.write', 'Create or edit condominiums'),
('condominiums.delete', 'Delete condominiums');

INSERT IGNORE INTO roles (id, name, description) VALUES
(4, 'syndic', 'Condominium syndic');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN (
  'condominiums.read',
  'condominiums.write',
  'condominiums.delete'
);

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 4, id, NULL
FROM permissions
WHERE permission IN (
  'dashboard.read',
  'dvrs.read',
  'cameras.read',
  'recordings.read',
  'live_wall.read',
  'live.manage',
  'replays.read',
  'replays.write'
);
