CREATE TABLE IF NOT EXISTS system_events (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    alert_id BIGINT UNSIGNED NOT NULL,
    event_type VARCHAR(100) NOT NULL,
    severity ENUM('low', 'medium', 'high', 'critical') NOT NULL,
    title VARCHAR(200) NOT NULL,
    message TEXT NOT NULL,
    source VARCHAR(100) NOT NULL,
    resource_type VARCHAR(50) NULL,
    resource_id BIGINT UNSIGNED NULL,
    state ENUM('new', 'acknowledged', 'resolved') NOT NULL DEFAULT 'new',
    acknowledged_by BIGINT UNSIGNED NULL,
    acknowledged_at TIMESTAMP NULL DEFAULT NULL,
    resolved_at TIMESTAMP NULL DEFAULT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uq_system_events_alert_id (alert_id),
    KEY idx_system_events_state (state, updated_at, id),
    KEY idx_system_events_severity (severity),
    KEY idx_system_events_source (source),
    KEY idx_system_events_event_type (event_type),
    KEY idx_system_events_resource (resource_type, resource_id),
    CONSTRAINT fk_system_events_alert_id FOREIGN KEY (alert_id) REFERENCES system_alerts(id) ON DELETE CASCADE,
    CONSTRAINT fk_system_events_acknowledged_by FOREIGN KEY (acknowledged_by) REFERENCES users(id) ON DELETE SET NULL
);

CREATE TABLE IF NOT EXISTS system_event_acknowledgements (
    id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    event_id BIGINT UNSIGNED NOT NULL,
    alert_id BIGINT UNSIGNED NOT NULL,
    acknowledged_by BIGINT UNSIGNED NULL,
    acknowledged_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_system_event_acknowledgements_event_time (event_id, acknowledged_at, id),
    CONSTRAINT fk_system_event_acknowledgements_event_id FOREIGN KEY (event_id) REFERENCES system_events(id) ON DELETE CASCADE,
    CONSTRAINT fk_system_event_acknowledgements_alert_id FOREIGN KEY (alert_id) REFERENCES system_alerts(id) ON DELETE CASCADE,
    CONSTRAINT fk_system_event_acknowledgements_acknowledged_by FOREIGN KEY (acknowledged_by) REFERENCES users(id) ON DELETE SET NULL
);

INSERT INTO system_events (
    alert_id,
    event_type,
    severity,
    title,
    message,
    source,
    resource_type,
    resource_id,
    state,
    acknowledged_by,
    acknowledged_at,
    resolved_at,
    created_at,
    updated_at
)
SELECT
    sa.id,
    sa.alert_type,
    sa.severity,
    sa.title,
    sa.message,
    sa.source,
    sa.resource_type,
    sa.resource_id,
    CASE
        WHEN sa.resolved = 1 THEN 'resolved'
        WHEN sa.acknowledged = 1 THEN 'acknowledged'
        ELSE 'new'
    END,
    sa.acknowledged_by,
    sa.acknowledged_at,
    sa.resolved_at,
    sa.created_at,
    sa.updated_at
FROM system_alerts sa
LEFT JOIN system_events se ON se.alert_id = sa.id
WHERE se.id IS NULL;

INSERT INTO system_event_acknowledgements (
    event_id,
    alert_id,
    acknowledged_by,
    acknowledged_at,
    created_at
)
SELECT
    se.id,
    sa.id,
    sa.acknowledged_by,
    sa.acknowledged_at,
    sa.acknowledged_at
FROM system_alerts sa
INNER JOIN system_events se ON se.alert_id = sa.id
LEFT JOIN system_event_acknowledgements sea ON sea.event_id = se.id
WHERE sa.acknowledged = 1
  AND sa.acknowledged_at IS NOT NULL
  AND sea.id IS NULL;
