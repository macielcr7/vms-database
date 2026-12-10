DELETE FROM system_config
WHERE `key` IN (
  'engine.rebalance.evacuation_engine_id',
  'engine.rebalance.evacuation_pod_name',
  'engine.rebalance.evacuation_started_at',
  'engine.rebalance.evacuation_requested_by'
);
