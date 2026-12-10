-- Initial schema for vms-database (MVP)
-- Derived from: docs/database-structure/schema.sql

-- ============================================================================
-- IAM
-- ============================================================================

CREATE TABLE IF NOT EXISTS roles (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(50) NOT NULL UNIQUE,
    description VARCHAR(255),
    status ENUM('active', 'inactive') DEFAULT 'active',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS permissions (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    permission VARCHAR(100) NOT NULL UNIQUE,
    description VARCHAR(255),
    status ENUM('active', 'inactive') DEFAULT 'active',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS users (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(50) NOT NULL UNIQUE,
    email VARCHAR(100) NOT NULL UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    full_name VARCHAR(100) NOT NULL,
    role_id BIGINT UNSIGNED NOT NULL,
    department VARCHAR(100),
    phone VARCHAR(20),
    avatar_url VARCHAR(255),
    status ENUM('active', 'inactive') DEFAULT 'active',
    last_login TIMESTAMP NULL,
    password_changed_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    force_password_change BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE RESTRICT,
    INDEX idx_users_username (username),
    INDEX idx_users_email (email),
    INDEX idx_users_role_id (role_id),
    INDEX idx_users_status (status)
);

CREATE TABLE IF NOT EXISTS role_permissions (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    role_id BIGINT UNSIGNED NOT NULL,
    permission_id BIGINT UNSIGNED NOT NULL,
    granted_by BIGINT UNSIGNED NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (role_id) REFERENCES roles(id) ON DELETE CASCADE,
    FOREIGN KEY (permission_id) REFERENCES permissions(id) ON DELETE CASCADE,
    FOREIGN KEY (granted_by) REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE KEY unique_role_permission (role_id, permission_id),
    INDEX idx_role_permissions_role_id (role_id),
    INDEX idx_role_permissions_permission (permission_id)
);

CREATE TABLE IF NOT EXISTS user_sessions (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT UNSIGNED NOT NULL,
    refresh_token_hash CHAR(64) NOT NULL UNIQUE,
    ip_address VARCHAR(45),
    user_agent VARCHAR(255),
    is_active BOOLEAN DEFAULT TRUE,
    last_activity TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    INDEX idx_user_sessions_user_id (user_id),
    INDEX idx_user_sessions_refresh_token_hash (refresh_token_hash),
    INDEX idx_user_sessions_is_active (is_active),
    INDEX idx_user_sessions_expires_at (expires_at)
);

CREATE TABLE IF NOT EXISTS user_activity_log (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT UNSIGNED NULL,
    action VARCHAR(100) NOT NULL,
    resource_type VARCHAR(50) NOT NULL,
    resource_id BIGINT UNSIGNED NULL,
    details JSON,
    ip_address VARCHAR(45),
    user_agent VARCHAR(255),
    session_id VARCHAR(255),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
    INDEX idx_user_activity_log_user_id (user_id),
    INDEX idx_user_activity_log_action (action),
    INDEX idx_user_activity_log_resource (resource_type, resource_id),
    INDEX idx_user_activity_log_created_at (created_at)
);

-- ============================================================================
-- RELIABILITY
-- ============================================================================

CREATE TABLE IF NOT EXISTS idempotency_keys (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    scope VARCHAR(64) NOT NULL,
    idempotency_key VARCHAR(128) NOT NULL,
    request_hash CHAR(64) NULL,
    status ENUM('started', 'completed', 'failed') NOT NULL DEFAULT 'started',
    response_json JSON NULL,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY unique_idempotency_scope_key (scope, idempotency_key),
    INDEX idx_idempotency_expires_at (expires_at),
    INDEX idx_idempotency_status (status)
);

-- ============================================================================
-- CATALOG
-- ============================================================================

CREATE TABLE IF NOT EXISTS dvrs (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(255),
    ip_address VARCHAR(45) NOT NULL UNIQUE,
    port INT DEFAULT 37777,
    username VARCHAR(50) NOT NULL,
    password VARCHAR(100) NULL,
    manufacturer VARCHAR(50) NOT NULL,
    model VARCHAR(100),
    firmware_version VARCHAR(50),
    serial_number VARCHAR(100) UNIQUE,
    status ENUM('active', 'inactive', 'error', 'offline') DEFAULT 'inactive',
    max_channels INT DEFAULT 32,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_dvrs_ip_address (ip_address),
    INDEX idx_dvrs_manufacturer (manufacturer),
    INDEX idx_dvrs_status (status)
);

CREATE TABLE IF NOT EXISTS cameras (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    dvr_id BIGINT UNSIGNED NOT NULL,
    channel INT NOT NULL DEFAULT 0,
    name VARCHAR(100) NOT NULL,
    description VARCHAR(255),
    model VARCHAR(100),
    stream_type ENUM('main', 'sub') DEFAULT 'main',
    status ENUM('active', 'inactive', 'error', 'offline') DEFAULT 'inactive',
    recording_enabled BOOLEAN DEFAULT TRUE,
    streaming_enabled BOOLEAN DEFAULT TRUE,
    continuous_stream_enabled BOOLEAN DEFAULT FALSE COMMENT 'Keep stream/producer active even without viewers/records',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    UNIQUE KEY uniq_cameras_dvr_channel (dvr_id, channel),
    INDEX idx_cameras_dvr_id (dvr_id),
    INDEX idx_cameras_status (status),
    INDEX idx_cameras_channel (channel)
);

-- ============================================================================
-- MEDIA
-- ============================================================================

CREATE TABLE IF NOT EXISTS recording_schedules (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    dvr_id BIGINT UNSIGNED NOT NULL,
    camera_id BIGINT UNSIGNED NOT NULL,
    user_id BIGINT UNSIGNED NULL,
    schedule_name VARCHAR(100) NOT NULL,
    enabled BOOLEAN DEFAULT FALSE,
    start_time TIME NULL DEFAULT '00:00:00',
    end_time TIME NULL DEFAULT '23:59:59',
    days_of_week JSON NULL COMMENT '[1,2,3,4,5,6,7] where 1=Monday',
    status ENUM('active', 'inactive') DEFAULT 'inactive' COMMENT 'Status do schedule',
    last_run_time TIMESTAMP NULL,
    next_run_time TIMESTAMP NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE,
    FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
    INDEX idx_recording_schedules_dvr_id (dvr_id),
    INDEX idx_recording_schedules_user_id (user_id),
    INDEX idx_recording_schedules_camera_id (camera_id),
    INDEX idx_recording_schedules_enabled (enabled),
    INDEX idx_recording_schedules_status (status),
    INDEX idx_recording_schedules_enabled_status (enabled, status),
    INDEX idx_recording_schedules_next_run (next_run_time)
);

CREATE TABLE IF NOT EXISTS recordings (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    dvr_id BIGINT UNSIGNED NOT NULL,
    camera_id BIGINT UNSIGNED NOT NULL,
    user_id BIGINT UNSIGNED NULL,
    file_name VARCHAR(50) NOT NULL,
    file_path VARCHAR(500) NOT NULL,
    file_size BIGINT DEFAULT 0,
    duration INT DEFAULT 0,
    start_time TIMESTAMP NOT NULL,
    end_time TIMESTAMP NOT NULL,
    recording_type ENUM('manual', 'motion', 'scheduled') NOT NULL DEFAULT 'manual',
    status ENUM('pending', 'processing', 'completed', 'failed') NOT NULL DEFAULT 'pending',
    schedule_id BIGINT UNSIGNED NULL,
    conversion_status ENUM('pending', 'queued', 'converting', 'completed', 'failed', 'skipped') NOT NULL DEFAULT 'pending',
    mp4_file_name VARCHAR(50) NULL,
    mp4_file_path VARCHAR(500) NULL,
    mp4_file_size BIGINT DEFAULT 0,
    mp4_duration_seconds FLOAT DEFAULT 0,
    conversion_started_at TIMESTAMP NULL,
    conversion_completed_at TIMESTAMP NULL,
    conversion_error TEXT NULL,
    conversion_attempts INT DEFAULT 0,
    original_deleted BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (schedule_id) REFERENCES recording_schedules(id) ON DELETE SET NULL,
    FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE,
    FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
    INDEX idx_recordings_camera_id (camera_id),
    INDEX idx_recordings_dvr_id (dvr_id),
    INDEX idx_recordings_status (status),
    INDEX idx_recordings_recording_type (recording_type),
    INDEX idx_recordings_start_time (start_time),
    INDEX idx_recordings_end_time (end_time),
    INDEX idx_recordings_created_at (created_at),
    INDEX idx_recordings_schedule_id (schedule_id),
    INDEX idx_recordings_type_status (recording_type, status),
    INDEX idx_recordings_conversion_status (conversion_status),
    INDEX idx_recordings_original_deleted (original_deleted)
);

CREATE TABLE IF NOT EXISTS replay_sessions (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    camera_id BIGINT UNSIGNED NOT NULL,
    dvr_id BIGINT UNSIGNED NOT NULL,
    user_id BIGINT UNSIGNED NULL,
    start_time DATETIME NOT NULL,
    end_time DATETIME NOT NULL,
    status ENUM('pending', 'downloading', 'completed', 'failed') DEFAULT 'pending',
    file_name VARCHAR(50),
    file_path VARCHAR(500),
    file_size BIGINT DEFAULT 0,
    conversion_status ENUM('pending', 'queued', 'converting', 'completed', 'failed', 'skipped') NOT NULL DEFAULT 'pending',
    mp4_file_name VARCHAR(50) NULL,
    mp4_file_path VARCHAR(500) NULL,
    mp4_file_size BIGINT DEFAULT 0,
    mp4_duration_seconds FLOAT DEFAULT 0,
    conversion_started_at TIMESTAMP NULL,
    conversion_completed_at TIMESTAMP NULL,
    conversion_error TEXT NULL,
    conversion_attempts INT DEFAULT 0,
    original_deleted BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (camera_id) REFERENCES cameras(id) ON DELETE CASCADE,
    FOREIGN KEY (dvr_id) REFERENCES dvrs(id) ON DELETE CASCADE,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE SET NULL,
    INDEX idx_replay_camera_id (camera_id),
    INDEX idx_replay_dvr_id (dvr_id),
    INDEX idx_replay_user_id (user_id),
    INDEX idx_replay_status (status),
    INDEX idx_replay_conversion_status (conversion_status),
    INDEX idx_replay_created_at (created_at),
    INDEX idx_replay_camera_status (camera_id, status)
);

-- ============================================================================
-- CONFIG + ALERTS
-- ============================================================================

CREATE TABLE IF NOT EXISTS system_config (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    `key` VARCHAR(100) NOT NULL UNIQUE,
    value TEXT NOT NULL,
    description VARCHAR(255),
    category VARCHAR(50),
    is_encrypted BOOLEAN DEFAULT FALSE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_system_config_key (`key`),
    INDEX idx_system_config_category (category)
);

CREATE TABLE IF NOT EXISTS system_alerts (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    alert_type VARCHAR(50) NOT NULL,
    severity ENUM('low', 'medium', 'high', 'critical') NOT NULL,
    title VARCHAR(200) NOT NULL,
    message TEXT NOT NULL,
    source VARCHAR(100) NOT NULL,
    resource_type VARCHAR(50) NULL,
    resource_id BIGINT UNSIGNED NULL,
    acknowledged BOOLEAN DEFAULT FALSE,
    acknowledged_by BIGINT UNSIGNED NULL,
    acknowledged_at TIMESTAMP NULL,
    resolved BOOLEAN DEFAULT FALSE,
    resolved_at TIMESTAMP NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    FOREIGN KEY (acknowledged_by) REFERENCES users(id) ON DELETE SET NULL,
    INDEX idx_system_alerts_type (alert_type),
    INDEX idx_system_alerts_severity (severity),
    INDEX idx_system_alerts_acknowledged (acknowledged),
    INDEX idx_system_alerts_resolved (resolved),
    INDEX idx_system_alerts_resource (resource_type, resource_id),
    INDEX idx_system_alerts_created_at (created_at)
);

-- ============================================================================
-- Seeds (MVP)
-- ============================================================================

INSERT IGNORE INTO permissions (permission, description) VALUES
('dvrs.read', 'View DVRs'),
('dvrs.write', 'Create or edit DVRs'),
('dvrs.delete', 'Delete DVRs'),
('cameras.read', 'View cameras'),
('cameras.write', 'Create or edit cameras'),
('cameras.delete', 'Delete cameras'),
('recordings.read', 'View recordings'),
('recordings.write', 'Create or edit recordings'),
('recordings.delete', 'Delete recordings'),
('users.read', 'View users'),
('users.write', 'Create or edit users'),
('users.delete', 'Delete users'),
('system.settings', 'Manage system settings'),
('system.monitoring', 'Access monitoring dashboards');

INSERT IGNORE INTO roles (id, name, description) VALUES
(1, 'admin', 'Administrator'),
(2, 'operator', 'Operator'),
(3, 'viewer', 'Viewer');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 1, id, NULL FROM permissions;

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 2, id, NULL
FROM permissions
WHERE permission IN ('dvrs.read','cameras.read','cameras.write','recordings.read','recordings.write');

INSERT IGNORE INTO role_permissions (role_id, permission_id, granted_by)
SELECT 3, id, NULL
FROM permissions
WHERE permission IN ('dvrs.read','cameras.read','recordings.read');

INSERT IGNORE INTO system_config (`key`, value, description, category) VALUES
('recording.retention_days', '30', 'Dias de retenção das gravações', 'recording'),
('recording.auto_cleanup', 'true', 'Limpeza automática de gravações expiradas', 'recording');
