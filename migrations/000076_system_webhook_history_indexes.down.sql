ALTER TABLE system_webhook_deliveries
  DROP INDEX idx_system_webhook_deliveries_attempted_at_endpoint_status,
  DROP INDEX idx_system_webhook_deliveries_endpoint_delivery_id,
  ALGORITHM = INPLACE,
  LOCK = NONE;
