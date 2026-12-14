-- Only new claims have an immutable window and an origin we can trust.
ALTER TABLE recording_schedule_runs
  ADD COLUMN scheduled_end DATETIME NULL,
  ADD COLUMN coverage_camera_id BIGINT UNSIGNED NULL,
  ADD COLUMN coverage_channel INT UNSIGNED NULL,
  ADD COLUMN coverage_dvr_id BIGINT UNSIGNED NULL,
  ADD COLUMN coverage_condominium_id BIGINT UNSIGNED NULL,
  ADD COLUMN coverage_check_at DATETIME NULL,
  ADD COLUMN coverage_alert_id BIGINT UNSIGNED NULL,
  ADD INDEX idx_schedule_coverage_due (coverage_check_at, schedule_id, scheduled_start);
