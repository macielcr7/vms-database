UPDATE recording_schedules
SET profile_id = NULL
WHERE profile_id = 0;

UPDATE recording_schedules
SET retention_days = NULL
WHERE retention_days = 0;

UPDATE recording_schedules rs
JOIN (
  SELECT camera_id
  FROM recording_schedules
  WHERE camera_id IS NOT NULL
    AND camera_id <> 0
  GROUP BY camera_id
  HAVING COUNT(*) = 1
) single_schedule_camera
  ON single_schedule_camera.camera_id = rs.camera_id
JOIN recording_policy_bindings camera_binding
  ON camera_binding.scope_kind = 'camera'
 AND camera_binding.scope_id = rs.camera_id
 AND camera_binding.recording_policy_id = rs.profile_id
SET
  rs.profile_id = NULL,
  rs.retention_days = NULL
WHERE rs.profile_id IS NOT NULL
  AND rs.profile_id <> 0;
