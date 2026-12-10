CREATE TABLE recording_policies (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name VARCHAR(100) NOT NULL,
  description VARCHAR(255) NOT NULL DEFAULT '',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  status ENUM('active', 'inactive') NOT NULL DEFAULT 'active',
  retention_days INT UNSIGNED DEFAULT NULL,
  start_time CHAR(8) NOT NULL,
  end_time CHAR(8) NOT NULL,
  days_of_week JSON NOT NULL,
  created_by_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  updated_by_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uniq_recording_policies_name (name),
  KEY idx_recording_policies_updated_at (updated_at),
  CONSTRAINT chk_recording_policies_days_of_week_json CHECK (JSON_VALID(days_of_week))
);
