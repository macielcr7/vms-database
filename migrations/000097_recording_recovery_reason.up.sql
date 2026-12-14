ALTER TABLE recording_schedule_runs
  ADD COLUMN recovery_reason VARCHAR(32) NULL,
  ADD COLUMN recovery_checked_at DATETIME(6) NULL,
  ADD COLUMN recovery_next_at DATETIME(6) NULL;
