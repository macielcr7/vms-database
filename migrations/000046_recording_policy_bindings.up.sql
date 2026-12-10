CREATE TABLE recording_policy_bindings (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  scope_kind VARCHAR(40) NOT NULL,
  scope_id BIGINT UNSIGNED NOT NULL,
  recording_policy_id BIGINT UNSIGNED NOT NULL,
  retention_days INT UNSIGNED DEFAULT NULL,
  created_by_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  updated_by_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uniq_recording_policy_bindings_scope (scope_kind, scope_id),
  KEY idx_recording_policy_bindings_policy (recording_policy_id, scope_kind)
);
