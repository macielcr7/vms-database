CREATE TABLE dvr_storage_health (
    dvr_id BIGINT UNSIGNED NOT NULL,
    state ENUM('healthy','degraded','unavailable','missing','unknown') NOT NULL,
    observed_at DATETIME(6) NOT NULL,
    disk_count SMALLINT UNSIGNED NOT NULL,
    failed_disks SMALLINT UNSIGNED NOT NULL,
    last_conclusive_state ENUM('healthy','degraded','unavailable','missing') NULL,
    last_conclusive_observed_at DATETIME(6) NULL,
    PRIMARY KEY (dvr_id),
    CONSTRAINT chk_dvr_storage_disk_counts CHECK (disk_count <= 256 AND failed_disks <= disk_count),
    CONSTRAINT fk_dvr_storage_health_dvr FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE
);

CREATE TABLE dvr_storage_channels (
    dvr_id BIGINT UNSIGNED NOT NULL,
    channel SMALLINT UNSIGNED NOT NULL,
    camera_id BIGINT UNSIGNED NOT NULL,
    observed_at DATETIME(6) NOT NULL,
    recording BOOLEAN NOT NULL,
    expected BOOLEAN NOT NULL,
    PRIMARY KEY (dvr_id, channel),
    CONSTRAINT fk_dvr_storage_channels_dvr FOREIGN KEY (dvr_id) REFERENCES dvr_storage_health(dvr_id) ON DELETE CASCADE,
    CONSTRAINT fk_dvr_storage_channels_camera FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE
);
