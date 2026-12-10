DELETE FROM role_permissions
WHERE permission_id IN (
  SELECT id
  FROM (
    SELECT id
    FROM permissions
    WHERE permission IN (
      'media_conversion_config.read',
      'media_conversion_config.write'
    )
  ) AS seeded_permissions
);

DELETE FROM permissions
WHERE permission IN (
  'media_conversion_config.read',
  'media_conversion_config.write'
);

DELETE FROM system_config
WHERE `key` = 'media.auto_conversion_enabled';
