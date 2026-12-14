CREATE TABLE system_camera_video_alert_state (
    camera_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    dvr_id BIGINT UNSIGNED NOT NULL,
    channel INT UNSIGNED NOT NULL,
    observed_at DATETIME(3) NOT NULL,
    profile ENUM('main','sub') NOT NULL,
    mode ENUM('tcp','mjpeg') NOT NULL,
    unavailable_windows TINYINT UNSIGNED NOT NULL,
    loss_windows TINYINT UNSIGNED NOT NULL,
    slow_windows TINYINT UNSIGNED NOT NULL,
    healthy_windows TINYINT UNSIGNED NOT NULL,
    main_tcp_fps DOUBLE NOT NULL,
    main_tcp_samples TINYINT UNSIGNED NOT NULL,
    main_mjpeg_fps DOUBLE NOT NULL,
    main_mjpeg_samples TINYINT UNSIGNED NOT NULL,
    sub_tcp_fps DOUBLE NOT NULL,
    sub_tcp_samples TINYINT UNSIGNED NOT NULL,
    sub_mjpeg_fps DOUBLE NOT NULL,
    sub_mjpeg_samples TINYINT UNSIGNED NOT NULL,
    active_alert_id BIGINT UNSIGNED NULL,
    CONSTRAINT fk_video_alert_state_camera FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE
);

CREATE INDEX idx_system_alerts_resource_type_open
    ON system_alerts (resource_type, resource_id, alert_type, resolved);
