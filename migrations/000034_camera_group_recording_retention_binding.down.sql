ALTER TABLE camera_groups
  DROP INDEX idx_camera_groups_recording_retention_days,
  DROP COLUMN recording_retention_days;
