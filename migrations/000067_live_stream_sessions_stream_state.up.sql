ALTER TABLE live_stream_sessions
  ADD COLUMN requested_stream_type ENUM('main','sub') NULL AFTER stream_id,
  ADD COLUMN effective_stream_type ENUM('main','sub') NULL AFTER requested_stream_type,
  ADD COLUMN stream_switch_reason VARCHAR(64) NULL AFTER effective_stream_type,
  ADD COLUMN stream_switched_at TIMESTAMP NULL AFTER stream_switch_reason,
  ADD INDEX idx_live_stream_sessions_camera_effective_stream (camera_id, effective_stream_type, expires_at);
