CREATE TABLE IF NOT EXISTS system_external_events (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  alert_id BIGINT UNSIGNED NOT NULL,
  event_type VARCHAR(100) NOT NULL,
  severity ENUM('low', 'medium', 'high', 'critical') NOT NULL,
  title VARCHAR(255) NOT NULL,
  message VARCHAR(2000) NOT NULL,
  source VARCHAR(255) NOT NULL,
  resource_type VARCHAR(50) NULL,
  resource_id BIGINT UNSIGNED NULL,
  deduplicated TINYINT(1) NOT NULL DEFAULT 0,
  correlation_id VARCHAR(120) NULL,
  request_id VARCHAR(120) NULL,
  idempotency_key VARCHAR(255) NULL,
  source_service VARCHAR(120) NULL,
  raw_payload_json JSON NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_system_external_events_alert_id (alert_id),
  KEY idx_system_external_events_source_created_at (source, created_at),
  KEY idx_system_external_events_resource (resource_type, resource_id, created_at),
  CONSTRAINT fk_system_external_events_alert
    FOREIGN KEY (alert_id) REFERENCES system_alerts(id)
      ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
