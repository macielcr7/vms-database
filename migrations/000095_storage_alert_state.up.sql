CREATE TABLE system_storage_alert_state (
    resource_type ENUM('dvr','camera') NOT NULL,
    resource_id BIGINT UNSIGNED NOT NULL,
    dvr_id BIGINT UNSIGNED NOT NULL,
    camera_id BIGINT UNSIGNED NULL,
    channel SMALLINT UNSIGNED NOT NULL,
    pending_since DATETIME(6) NULL,
    failing BOOLEAN NOT NULL,
    active_alert_id BIGINT UNSIGNED NULL,
    PRIMARY KEY (resource_type, resource_id, dvr_id, channel),
    CONSTRAINT fk_storage_alert_dvr FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    CONSTRAINT fk_storage_alert_camera FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE,
    CONSTRAINT fk_storage_alert_active FOREIGN KEY (active_alert_id) REFERENCES system_alerts(id) ON DELETE SET NULL
);
