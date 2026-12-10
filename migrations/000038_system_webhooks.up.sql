CREATE TABLE IF NOT EXISTS system_webhook_endpoints (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  name VARCHAR(120) NOT NULL,
  description VARCHAR(255) NULL,
  url VARCHAR(2048) NOT NULL,
  status ENUM('active', 'inactive') NOT NULL DEFAULT 'active',
  bearer_token VARCHAR(1024) NULL,
  secret VARCHAR(255) NULL,
  timeout_seconds INT UNSIGNED NOT NULL DEFAULT 5,
  min_severity ENUM('low', 'medium', 'high', 'critical') NOT NULL DEFAULT 'low',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uq_system_webhook_endpoints_name (name),
  KEY idx_system_webhook_endpoints_status_updated_at (status, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS system_webhook_deliveries (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  endpoint_id BIGINT UNSIGNED NULL,
  endpoint_name VARCHAR(120) NOT NULL,
  endpoint_url VARCHAR(2048) NOT NULL,
  endpoint_scope ENUM('managed', 'environment') NOT NULL,
  alert_id BIGINT UNSIGNED NOT NULL,
  webhook_event VARCHAR(64) NOT NULL,
  status ENUM('success', 'failed') NOT NULL,
  http_status INT UNSIGNED NULL,
  duration_ms INT UNSIGNED NOT NULL DEFAULT 0,
  error_message VARCHAR(1000) NULL,
  attempted_at DATETIME NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_system_webhook_deliveries_endpoint_attempted_at (endpoint_id, attempted_at),
  KEY idx_system_webhook_deliveries_status_attempted_at (status, attempted_at),
  KEY idx_system_webhook_deliveries_alert_id (alert_id),
  CONSTRAINT fk_system_webhook_deliveries_endpoint
    FOREIGN KEY (endpoint_id) REFERENCES system_webhook_endpoints(id)
    ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
