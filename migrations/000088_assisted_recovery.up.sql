-- NULL leaves legacy requests and their history untouched. New assisted requests
-- have a durable identity shared by every operator, even after a lost response.
ALTER TABLE period_recordings
  ADD COLUMN assisted_recovery TINYINT UNSIGNED NULL DEFAULT NULL,
  ADD UNIQUE KEY uq_period_assisted (camera_id, dvr_id, start_time, end_time, assisted_recovery),
  ADD INDEX idx_period_camera_window (camera_id, end_time, start_time);
