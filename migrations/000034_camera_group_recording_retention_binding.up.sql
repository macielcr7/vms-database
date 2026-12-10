ALTER TABLE camera_groups
  ADD COLUMN recording_retention_days INT UNSIGNED NULL AFTER recording_profile_id,
  ADD INDEX idx_camera_groups_recording_retention_days (recording_retention_days);
