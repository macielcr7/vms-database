INSERT INTO recording_policy_bindings (
  scope_kind,
  scope_id,
  recording_policy_id,
  retention_days,
  created_by_user_id,
  updated_by_user_id
)
SELECT
  'recording_schedule' AS scope_kind,
  rs.id AS scope_id,
  NULL AS recording_policy_id,
  rs.retention_days AS retention_days,
  COALESCE(rs.user_id, 0) AS created_by_user_id,
  COALESCE(rs.user_id, 0) AS updated_by_user_id
FROM recording_schedules rs
WHERE rs.retention_days IS NOT NULL
  AND rs.retention_days <> 0
  AND NOT EXISTS (
    SELECT 1
    FROM recording_policy_bindings rpb
    WHERE rpb.scope_kind = 'recording_schedule'
      AND rpb.scope_id = rs.id
  );

UPDATE recording_schedules rs
SET rs.retention_days = NULL
WHERE EXISTS (
  SELECT 1
  FROM recording_policy_bindings rpb
  WHERE rpb.scope_kind = 'recording_schedule'
    AND rpb.scope_id = rs.id
)
  AND rs.retention_days IS NOT NULL
  AND rs.retention_days <> 0;
