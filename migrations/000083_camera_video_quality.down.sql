DROP TABLE IF EXISTS system_camera_video_quality_hours;

ALTER TABLE system_device_health_snapshots
    DROP COLUMN last_video_report_at;
