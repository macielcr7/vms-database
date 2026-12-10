INSERT INTO system_config (`key`, value, description, category)
VALUES ('recording.profiles', '[]', 'Perfis reutilizaveis de gravacao semanal', 'recording')
ON DUPLICATE KEY UPDATE
  description = VALUES(description),
  category = VALUES(category);
