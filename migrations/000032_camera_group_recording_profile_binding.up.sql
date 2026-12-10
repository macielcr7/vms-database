ALTER TABLE camera_groups
  ADD COLUMN recording_profile_id BIGINT UNSIGNED NULL AFTER dvr_id,
  ADD INDEX idx_camera_groups_recording_profile_id (recording_profile_id);
