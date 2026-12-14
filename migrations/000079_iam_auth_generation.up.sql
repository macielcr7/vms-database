ALTER TABLE users ADD COLUMN auth_generation BIGINT UNSIGNED NOT NULL DEFAULT 1;

UPDATE user_sessions AS s
JOIN users AS u ON u.id = s.user_id
SET s.is_active = FALSE, s.updated_at = CURRENT_TIMESTAMP
WHERE s.is_active = TRUE AND NOT (u.status <=> 'active');

-- Fresh public schemas have no demo administrator or reserved user.
-- Preserve assignments on provisioned installations, including revoked grants.
INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT r.id, p.id, NULL
FROM roles AS r
JOIN permissions AS p ON p.status='active'
WHERE r.id=1 AND r.name='admin'
  AND p.permission IN ('recording_schedules.read', 'recording_schedules.write', 'evidence.read',
                       'service_accounts.read', 'service_accounts.write', 'service_accounts.delete')
  AND NOT EXISTS (SELECT 1 FROM users)
  AND NOT EXISTS (SELECT 1 FROM user_activity_log)
  AND EXISTS (SELECT 1 FROM information_schema.tables
              WHERE table_schema=DATABASE() AND table_name='users' AND auto_increment=1);
