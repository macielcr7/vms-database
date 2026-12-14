ALTER TABLE recording_schedule_runs
  ADD INDEX idx_schedule_coverage_start (scheduled_start, schedule_id);

-- An observation is a change in measured coverage, not an alert acknowledgement.
CREATE TABLE recording_coverage_history (
  id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  schedule_id BIGINT UNSIGNED NOT NULL,
  scheduled_start DATETIME NOT NULL,
  observed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  state ENUM('covered','gap','review','recovered') NOT NULL,
  gaps JSON NOT NULL,
  INDEX idx_coverage_occurrence (schedule_id, scheduled_start, id),
  CONSTRAINT fk_coverage_occurrence FOREIGN KEY (schedule_id, scheduled_start)
    REFERENCES recording_schedule_runs (schedule_id, scheduled_start) ON DELETE CASCADE
) ENGINE=InnoDB;
