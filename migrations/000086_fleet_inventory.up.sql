CREATE INDEX idx_system_alerts_resource_priority
    ON system_alerts (resource_type, resource_id, resolved, acknowledged, updated_at DESC, id DESC);
