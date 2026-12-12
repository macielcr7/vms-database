CREATE TABLE recording_schedule_runs (
    schedule_id BIGINT UNSIGNED NOT NULL,
    scheduled_start DATETIME NOT NULL,
    schedule_version CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    owner_token VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
    lease_expires_at DATETIME(6) DEFAULT NULL,
    recording_id BIGINT UNSIGNED DEFAULT NULL,
    outcome ENUM('started', 'skipped') DEFAULT NULL,
    outcome_reason VARCHAR(64) DEFAULT NULL,
    finished_at DATETIME(6) DEFAULT NULL,
    PRIMARY KEY (schedule_id, scheduled_start),
    CONSTRAINT fk_recording_schedule_runs_schedule
        FOREIGN KEY (schedule_id) REFERENCES recording_schedules(id) ON DELETE CASCADE
) ENGINE=InnoDB;
