ALTER TABLE system_webhook_deliveries
  ADD INDEX idx_system_webhook_deliveries_attempted_at_endpoint_status (attempted_at, endpoint_id, status),
  ADD INDEX idx_system_webhook_deliveries_endpoint_delivery_id (endpoint_id, id),
  ALGORITHM = INPLACE,
  LOCK = NONE;
