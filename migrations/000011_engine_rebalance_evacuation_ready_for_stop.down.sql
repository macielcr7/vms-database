DELETE FROM system_config
WHERE `key` IN (
  'engine.rebalance.evacuation_ready_for_stop_at',
  'engine.rebalance.evacuation_ready_for_stop_by'
);
