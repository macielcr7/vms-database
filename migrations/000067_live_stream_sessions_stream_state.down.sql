ALTER TABLE live_stream_sessions
  DROP INDEX idx_live_stream_sessions_camera_effective_stream,
  DROP COLUMN stream_switched_at,
  DROP COLUMN stream_switch_reason,
  DROP COLUMN effective_stream_type,
  DROP COLUMN requested_stream_type;
