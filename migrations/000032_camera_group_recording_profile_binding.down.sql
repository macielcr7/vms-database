ALTER TABLE camera_groups
  DROP INDEX idx_camera_groups_recording_profile_id,
  DROP COLUMN recording_profile_id;
