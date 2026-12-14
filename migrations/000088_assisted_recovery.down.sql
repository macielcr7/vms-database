ALTER TABLE period_recordings
  DROP INDEX idx_period_camera_window,
  DROP INDEX uq_period_assisted,
  DROP COLUMN assisted_recovery;
