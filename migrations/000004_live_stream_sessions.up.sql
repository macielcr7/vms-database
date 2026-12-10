CREATE TABLE IF NOT EXISTS live_stream_sessions (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    dvr_id BIGINT UNSIGNED NOT NULL,
    camera_id BIGINT UNSIGNED NOT NULL,
    user_id BIGINT UNSIGNED NULL,
    stream_id VARCHAR(255) NULL,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE,
    FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
    INDEX idx_live_stream_sessions_dvr_id (dvr_id),
    INDEX idx_live_stream_sessions_camera_id (camera_id),
    INDEX idx_live_stream_sessions_user_id (user_id),
    INDEX idx_live_stream_sessions_expires_at (expires_at),
    INDEX idx_live_stream_sessions_camera_expires_at (camera_id, expires_at)
);
