-- Keep the original identity even if the schedule is removed. The worker
-- must then refuse to dispatch, not silently downgrade to a manual request.
ALTER TABLE period_recordings
  ADD COLUMN auto_schedule_id BIGINT UNSIGNED NULL,
  ADD COLUMN auto_scheduled_start DATETIME NULL,
  ADD COLUMN auto_capacity_retries TINYINT UNSIGNED NOT NULL DEFAULT 0,
  ADD INDEX idx_period_auto_origin (auto_schedule_id, auto_scheduled_start);

-- Fixed pool, shared by all schedulers. Completed slots are reused lazily.
CREATE TABLE recording_recovery_slots (
  slot_id TINYINT UNSIGNED PRIMARY KEY,
  period_id BIGINT UNSIGNED NULL UNIQUE,
  CONSTRAINT fk_recovery_period FOREIGN KEY (period_id) REFERENCES period_recordings(id) ON DELETE SET NULL
) ENGINE=InnoDB;

INSERT INTO recording_recovery_slots (slot_id)
VALUES (1),(2),(3),(4),(5),(6),(7),(8),(9),(10),(11),(12),(13),(14),(15),(16);
