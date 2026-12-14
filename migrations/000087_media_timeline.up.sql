-- Narrow recent windows by camera and end time. Longer media may begin
-- before the selected day, so a lower bound on start_time would omit them.
CREATE INDEX idx_recordings_camera_window
    ON recordings (camera_id, end_time, start_time) ALGORITHM=INPLACE LOCK=NONE;

CREATE INDEX idx_replay_camera_window
    ON replay_sessions (camera_id, end_time, start_time) ALGORITHM=INPLACE LOCK=NONE;
