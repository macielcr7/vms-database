ALTER TABLE roles
    ADD COLUMN delegated_assignable BOOLEAN NOT NULL DEFAULT FALSE AFTER status;

UPDATE roles
SET delegated_assignable = TRUE
WHERE name IN ('operator', 'viewer');

INSERT IGNORE INTO roles (name, description, status, delegated_assignable)
VALUES ('delegated_admin', 'Delegated administrator', 'active', TRUE);

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT r.id, p.id, NULL
FROM roles r
INNER JOIN permissions p ON p.permission IN (
    'users.read',
    'users.write',
    'users.delete',
    'service_accounts.read',
    'service_accounts.write',
    'service_accounts.delete',
    'sso.read',
    'sso.write',
    'auth_activity.read'
)
WHERE r.name = 'delegated_admin';
