DELETE FROM role_permissions
WHERE role_id = 4
   OR permission_id IN (
        SELECT id
        FROM (
            SELECT id
            FROM permissions
            WHERE permission IN (
              'condominiums.read',
              'condominiums.write',
              'condominiums.delete'
            )
        ) AS seeded_permissions
   );

DELETE FROM permissions
WHERE permission IN (
  'condominiums.read',
  'condominiums.write',
  'condominiums.delete'
);

DELETE FROM roles
WHERE id = 4 AND name = 'syndic';
