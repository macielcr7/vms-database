DELETE FROM system_config
WHERE `key` IN (
  'engine.rebalance.draining_engine_ids',
  'engine.rebalance.draining_pod_names'
);
