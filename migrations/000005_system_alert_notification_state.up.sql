CREATE TABLE IF NOT EXISTS system_alert_notification_states (
    alert_id BIGINT UNSIGNED NOT NULL,
    channel VARCHAR(50) NOT NULL,
    last_notified_severity ENUM('low', 'medium', 'high', 'critical') NOT NULL,
    last_notified_at TIMESTAMP NOT NULL,
    notification_count BIGINT UNSIGNED NOT NULL DEFAULT 1,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (alert_id, channel),
    INDEX idx_system_alert_notification_states_last_notified_at (last_notified_at),
    CONSTRAINT fk_system_alert_notification_states_alert
        FOREIGN KEY (alert_id) REFERENCES system_alerts(id)
        ON DELETE CASCADE
);
