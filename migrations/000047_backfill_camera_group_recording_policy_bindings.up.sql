INSERT INTO recording_policy_bindings (
  scope_kind,
  scope_id,
  recording_policy_id,
  retention_days,
  created_by_user_id,
  updated_by_user_id
)
SELECT
  'camera_group' AS scope_kind,
  cg.id AS scope_id,
  COALESCE(cg.recording_profile_id, 0) AS recording_policy_id,
  cg.recording_retention_days AS retention_days,
  0 AS created_by_user_id,
  0 AS updated_by_user_id
FROM camera_groups cg
WHERE (cg.recording_profile_id IS NOT NULL OR cg.recording_retention_days IS NOT NULL)
  AND NOT EXISTS (
    SELECT 1
    FROM recording_policy_bindings rpb
    WHERE rpb.scope_kind = 'camera_group'
      AND rpb.scope_id = cg.id
  );
