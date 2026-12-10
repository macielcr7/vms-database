CREATE TABLE bulk_operation_jobs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  operation_kind VARCHAR(120) NOT NULL,
  scope_kind VARCHAR(60) NOT NULL,
  scope_id BIGINT UNSIGNED NOT NULL,
  created_by_user_id BIGINT UNSIGNED NOT NULL,
  status ENUM('pending', 'running', 'completed', 'failed', 'partial') NOT NULL DEFAULT 'pending',
  status_message VARCHAR(500) NOT NULL DEFAULT '',
  request_payload_json JSON DEFAULT NULL,
  total_items INT UNSIGNED NOT NULL DEFAULT 0,
  processed_items INT UNSIGNED NOT NULL DEFAULT 0,
  succeeded_items INT UNSIGNED NOT NULL DEFAULT 0,
  failed_items INT UNSIGNED NOT NULL DEFAULT 0,
  started_at TIMESTAMP NULL DEFAULT NULL,
  completed_at TIMESTAMP NULL DEFAULT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_bulk_operation_jobs_scope (scope_kind, scope_id, created_at),
  KEY idx_bulk_operation_jobs_operation (operation_kind, created_at),
  KEY idx_bulk_operation_jobs_status (status, created_at),
  KEY idx_bulk_operation_jobs_creator (created_by_user_id, created_at)
);

CREATE TABLE bulk_operation_job_items (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  job_id BIGINT UNSIGNED NOT NULL,
  resource_kind VARCHAR(60) NOT NULL,
  resource_id BIGINT UNSIGNED NOT NULL,
  status ENUM('pending', 'running', 'completed', 'failed', 'skipped') NOT NULL DEFAULT 'pending',
  result_message VARCHAR(500) NOT NULL DEFAULT '',
  processed_at TIMESTAMP NULL DEFAULT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uniq_bulk_operation_job_items_resource (job_id, resource_kind, resource_id),
  KEY idx_bulk_operation_job_items_job (job_id, status, created_at)
);
