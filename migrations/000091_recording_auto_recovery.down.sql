-- Stop scheduler workers before rollback. Do not turn a queued automatic
-- request into an ordinary assisted download without its origin checks.
UPDATE period_recordings p
LEFT JOIN replay_sessions r ON r.id=p.replay_session_id
SET p.status='canceled',p.status_message='automatic_recovery_rollback',
    p.run_owner_token=NULL,p.run_lease_expires_at=NULL
WHERE p.auto_schedule_id IS NOT NULL AND p.status IN ('pending','scheduled','processing')
  AND (p.replay_session_id IS NULL OR (r.status='pending' AND r.period_run_unstarted_for_id=p.id));

UPDATE replay_sessions r JOIN period_recordings p ON p.replay_session_id=r.id
SET r.status='failed',r.conversion_status='skipped',r.conversion_error='automatic_recovery_rollback',
    r.period_run_unstarted_for_id=NULL
WHERE p.auto_schedule_id IS NOT NULL AND p.status_message='automatic_recovery_rollback'
  AND r.status='pending' AND r.period_run_unstarted_for_id=p.id;

DROP TABLE recording_recovery_slots;
ALTER TABLE period_recordings
  DROP INDEX idx_period_auto_origin,
  DROP COLUMN auto_schedule_id,
  DROP COLUMN auto_capacity_retries,
  DROP COLUMN auto_scheduled_start;
