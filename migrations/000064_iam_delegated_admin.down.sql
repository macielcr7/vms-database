UPDATE users u
INNER JOIN roles r ON r.id = u.role_id
SET u.role_id = 2
WHERE r.name = 'delegated_admin';

UPDATE service_accounts sa
INNER JOIN roles r ON r.id = sa.role_id
SET sa.role_id = 2
WHERE r.name = 'delegated_admin';

UPDATE live_wall_layouts lw
INNER JOIN roles r ON r.id = lw.shared_role_id
SET lw.shared_role_id = NULL
WHERE r.name = 'delegated_admin';

DELETE rp
FROM role_permissions rp
INNER JOIN roles r ON r.id = rp.role_id
WHERE r.name = 'delegated_admin';

DELETE FROM roles
WHERE name = 'delegated_admin';

ALTER TABLE roles
    DROP COLUMN delegated_assignable;
