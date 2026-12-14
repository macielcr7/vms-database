-- The video clock is independent of lease renewals and catalog snapshots.
ALTER TABLE system_device_health_snapshots
    ADD COLUMN last_video_report_at DATETIME(3) NULL;

-- One slot per UTC hour for the last 30 days. Reuse the slot on wraparound
-- instead of growing one row per sample or relying on an external cleanup job.
CREATE TABLE system_camera_video_quality_hours (
    camera_id BIGINT UNSIGNED NOT NULL,
    hour_slot SMALLINT UNSIGNED NOT NULL,
    dvr_id BIGINT UNSIGNED NOT NULL,
    channel INT UNSIGNED NOT NULL,
    hour_start DATETIME NOT NULL,
    first_sample_at DATETIME(3) NOT NULL,
    observed_at DATETIME(3) NOT NULL,
    valid_count INT UNSIGNED NOT NULL,
    no_video_count INT UNSIGNED NOT NULL,
    frozen_count INT UNSIGNED NOT NULL,
    total_dropped_packets BIGINT UNSIGNED NOT NULL,
    video_state ENUM('ok','no_video','frozen') NOT NULL,
    profile ENUM('main','sub') NOT NULL,
    mode ENUM('tcp','mjpeg') NOT NULL,
    fps DOUBLE NOT NULL,
    bitrate_kbps INT UNSIGNED NOT NULL,
    dropped_packets BIGINT UNSIGNED NOT NULL,
    window_ms INT UNSIGNED NOT NULL,
    PRIMARY KEY (camera_id, hour_slot),
    CONSTRAINT chk_video_quality_hour_slot CHECK (hour_slot < 720),
    CONSTRAINT fk_video_quality_camera FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE
);
