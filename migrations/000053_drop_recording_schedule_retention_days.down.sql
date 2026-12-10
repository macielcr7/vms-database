ALTER TABLE recording_schedules
  ADD COLUMN retention_days INT UNSIGNED NULL AFTER schedule_name,
  ADD INDEX idx_recording_schedules_retention_days (retention_days);

UPDATE recording_schedules rs
LEFT JOIN recording_policy_bindings rpb
  ON rpb.scope_kind = 'recording_schedule'
 AND rpb.scope_id = rs.id
LEFT JOIN recording_policies rp
  ON rp.id = rpb.recording_policy_id
SET rs.retention_days = COALESCE(rpb.retention_days, rp.retention_days)
WHERE COALESCE(rpb.retention_days, rp.retention_days) IS NOT NULL
  AND COALESCE(rpb.retention_days, rp.retention_days) <> 0;
