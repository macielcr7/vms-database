UPDATE recording_schedules rs
JOIN recording_policy_bindings rpb
  ON rpb.scope_kind = 'recording_schedule'
 AND rpb.scope_id = rs.id
SET rs.retention_days = COALESCE(rpb.retention_days, rs.retention_days)
WHERE rpb.retention_days IS NOT NULL
  AND rpb.retention_days <> 0;

DELETE FROM recording_policy_bindings
WHERE scope_kind = 'recording_schedule'
  AND recording_policy_id IS NULL;
