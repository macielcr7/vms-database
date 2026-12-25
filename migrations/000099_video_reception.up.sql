CREATE TABLE system_camera_video_reception_hours (
    camera_id BIGINT UNSIGNED NOT NULL,
    hour_start DATETIME NOT NULL,
    profile ENUM('main','sub') NOT NULL,
    window_count BIGINT UNSIGNED NOT NULL DEFAULT 0,
    received_packets BIGINT UNSIGNED NOT NULL DEFAULT 0,
    lost_packets BIGINT UNSIGNED NOT NULL DEFAULT 0,
    loss_windows BIGINT UNSIGNED NOT NULL DEFAULT 0,
    last_observed_at DATETIME(6) NOT NULL,
    PRIMARY KEY (camera_id, hour_start, profile),
    KEY idx_video_reception_hours_retention (hour_start),
    CONSTRAINT fk_video_reception_hours_camera
        FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE
);

CREATE TABLE system_camera_video_reception_sessions (
    session_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    camera_id BIGINT UNSIGNED NOT NULL,
    observed_at DATETIME(6) NOT NULL,
    profile ENUM('main','sub') NOT NULL,
    losses TINYINT UNSIGNED NOT NULL DEFAULT 0,
    healthy TINYINT UNSIGNED NOT NULL DEFAULT 0,
    degraded BOOLEAN NOT NULL DEFAULT FALSE,
    KEY idx_video_reception_sessions_camera_state (camera_id, degraded, observed_at),
    KEY idx_video_reception_sessions_retention (observed_at),
    CONSTRAINT fk_video_reception_sessions_camera
        FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE
);

CREATE TABLE system_camera_video_reception_alert_state (
    camera_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    active_alert_id BIGINT UNSIGNED NULL,
    CONSTRAINT fk_video_reception_alert_state_camera
        FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE,
    CONSTRAINT fk_video_reception_alert_state_alert
        FOREIGN KEY (active_alert_id) REFERENCES system_alerts(id) ON DELETE SET NULL
);
