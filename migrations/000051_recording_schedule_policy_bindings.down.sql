DELETE FROM recording_policy_bindings
WHERE scope_kind = 'recording_schedule';

UPDATE recording_policy_bindings
SET recording_policy_id = 0
WHERE recording_policy_id IS NULL;

ALTER TABLE recording_policy_bindings
  MODIFY COLUMN recording_policy_id BIGINT UNSIGNED NOT NULL;
