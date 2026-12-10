INSERT IGNORE INTO permissions (permission, description) VALUES
('recording_schedules.read', 'View recording schedules'),
('recording_schedules.write', 'Create or edit recording schedules');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 2, id, NULL
FROM permissions
WHERE permission IN ('recording_schedules.read', 'recording_schedules.write');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 3, id, NULL
FROM permissions
WHERE permission IN ('recording_schedules.read');
