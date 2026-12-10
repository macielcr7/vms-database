INSERT INTO recording_policy_bindings (
  scope_kind,
  scope_id,
  recording_policy_id,
  retention_days,
  created_by_user_id,
  updated_by_user_id
)
SELECT
  'camera' AS scope_kind,
  rs.camera_id AS scope_id,
  rs.profile_id AS recording_policy_id,
  NULLIF(rs.retention_days, 0) AS retention_days,
  COALESCE(rs.user_id, 0) AS created_by_user_id,
  COALESCE(rs.user_id, 0) AS updated_by_user_id
FROM recording_schedules rs
WHERE rs.camera_id IS NOT NULL
  AND rs.camera_id <> 0
  AND rs.profile_id IS NOT NULL
  AND rs.profile_id <> 0
  AND rs.id = (
    SELECT rs2.id
    FROM recording_schedules rs2
    WHERE rs2.camera_id = rs.camera_id
      AND rs2.profile_id IS NOT NULL
      AND rs2.profile_id <> 0
    ORDER BY rs2.updated_at DESC, rs2.id DESC
    LIMIT 1
  )
  AND NOT EXISTS (
    SELECT 1
    FROM recording_policy_bindings rpb
    WHERE rpb.scope_kind = 'camera'
      AND rpb.scope_id = rs.camera_id
  );
