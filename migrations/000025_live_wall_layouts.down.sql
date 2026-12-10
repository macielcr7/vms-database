DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id
  FROM (
    SELECT id
    FROM permissions
    WHERE permission IN (
      'live_wall.write'
    )
  ) AS seeded_permissions
);

DELETE FROM permissions
WHERE permission IN (
  'live_wall.write'
);

DROP TABLE IF EXISTS live_wall_layouts;
