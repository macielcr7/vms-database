-- The origin is immutable. Catalog changes must not transfer an incident's
-- comments or history to a new condominium. Zero denotes an unassigned DVR.
CREATE TABLE storage_incidents (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    dvr_id BIGINT UNSIGNED NOT NULL,
    condominium_id BIGINT UNSIGNED NOT NULL,
    opened_at DATETIME(6) NOT NULL,
    recovered_at DATETIME(6) NULL,
    closed_at DATETIME(6) NULL,
    owner_id BIGINT UNSIGNED NULL,
    due_at DATETIME(6) NULL,
    muted_until DATETIME(6) NULL,
    revision BIGINT UNSIGNED NOT NULL DEFAULT 1,
    active_dvr BIGINT UNSIGNED GENERATED ALWAYS AS (IF(recovered_at IS NULL, dvr_id, NULL)) STORED,
    UNIQUE KEY uq_incident_active (active_dvr, condominium_id),
    KEY idx_incident_dvr (dvr_id, condominium_id, recovered_at),
    KEY idx_incident_scope (condominium_id, closed_at, id),
    KEY idx_incident_queue (closed_at, id)
);

CREATE TABLE storage_incident_members (
    incident_id BIGINT UNSIGNED NOT NULL,
    alert_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    camera_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    channel INT UNSIGNED NOT NULL DEFAULT 0,
    started_at DATETIME(6) NOT NULL,
    ended_at DATETIME(6) NULL,
    KEY idx_incident_members (incident_id, ended_at, alert_id),
    CONSTRAINT fk_incident_members_parent FOREIGN KEY (incident_id) REFERENCES storage_incidents (id) ON DELETE CASCADE
);

CREATE TABLE storage_incident_events (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
    incident_id BIGINT UNSIGNED NOT NULL,
    actor_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
    action VARCHAR(32) NOT NULL,
    comment VARCHAR(500) NOT NULL DEFAULT '',
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    notification BOOLEAN NOT NULL DEFAULT FALSE,
    KEY idx_incident_events (incident_id, id),
    CONSTRAINT fk_incident_events_parent FOREIGN KEY (incident_id) REFERENCES storage_incidents (id) ON DELETE CASCADE
);
