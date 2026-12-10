INSERT IGNORE INTO system_config (`key`, value, description, category) VALUES
('media.auto_conversion_enabled', 'true', 'Enable automatic conversion for recordings and replays after capture completion', 'media');

INSERT IGNORE INTO permissions (permission, description) VALUES
('media_conversion_config.read', 'View media conversion automation configuration'),
('media_conversion_config.write', 'Update media conversion automation configuration');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL
FROM permissions
WHERE permission IN (
  'media_conversion_config.read',
  'media_conversion_config.write'
);
