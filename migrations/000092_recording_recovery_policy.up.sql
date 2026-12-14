-- Coordinates are kept with each override. A moved camera or DVR must never
-- inherit a previous tenant's policy. "inherit" is retained for revision checks.
CREATE TABLE recording_recovery_policies (
  scope ENUM('condominium','dvr','camera') NOT NULL,
  target_id BIGINT UNSIGNED NOT NULL,
  condominium_id BIGINT UNSIGNED NOT NULL,
  dvr_id BIGINT UNSIGNED NOT NULL,
  mode ENUM('inherit','enabled','disabled') NOT NULL,
  max_seconds INT UNSIGNED NOT NULL,
  revision BIGINT UNSIGNED NOT NULL,
  updated_by BIGINT UNSIGNED NOT NULL,
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (scope, target_id),
  CONSTRAINT chk_recovery_policy_duration CHECK (
    (mode = 'enabled' AND max_seconds BETWEEN 1 AND 3600)
    OR (mode IN ('inherit', 'disabled') AND max_seconds = 0)
  )
) ENGINE=InnoDB;

-- Last accepted scheduler configuration. This is telemetry, never authority
-- to bypass a running scheduler's limits or turn a disabled worker on.
CREATE TABLE recording_recovery_runtime (
  id TINYINT UNSIGNED PRIMARY KEY,
  scheduler_limit INT UNSIGNED NOT NULL,
  max_seconds INT UNSIGNED NOT NULL,
  camera_ids JSON NOT NULL,
  observed_at DATETIME(6) NOT NULL,
  CONSTRAINT chk_recovery_runtime_id CHECK (id = 1)
) ENGINE=InnoDB;

ALTER TABLE period_recordings
  ADD COLUMN auto_dispatches TINYINT UNSIGNED NOT NULL DEFAULT 0;

-- Preserve the original timestamp. A queued capacity retry has already
-- consumed one dispatch per refusal, not a further attempt for the queue.
UPDATE period_recordings p JOIN replay_sessions r ON r.id=p.replay_session_id
SET p.auto_dispatches=p.auto_capacity_retries + IF(
  r.period_run_unstarted_for_id IS NULL AND
  (p.status_message IN ('replay_started','replay_failed','replay_capacity_reached')
   OR p.status_message LIKE 'engine_attempt_uncertain:%' OR r.status IN ('downloading','completed')),1,0),
    p.updated_at=p.updated_at
WHERE p.auto_schedule_id IS NOT NULL;
