DELETE FROM system_config
WHERE `key` IN (
  'engine.rebalance.last_completed_engine_id',
  'engine.rebalance.last_completed_pod_name',
  'engine.rebalance.last_completed_at',
  'engine.rebalance.last_completed_by'
);
