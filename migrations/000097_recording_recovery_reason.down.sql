ALTER TABLE recording_schedule_runs
  DROP COLUMN recovery_reason,
  DROP COLUMN recovery_checked_at,
  DROP COLUMN recovery_next_at;
