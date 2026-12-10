ALTER TABLE system_alert_notification_states
    ADD COLUMN remote_resource_id VARCHAR(100) NULL AFTER notification_count,
    ADD COLUMN remote_resource_url VARCHAR(500) NULL AFTER remote_resource_id;
