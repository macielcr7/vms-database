INSERT INTO system_config (`key`, `value`, `description`, `category`) VALUES
('engine.rebalance.last_completed_engine_id', '', 'Engine do último handoff concluído de rebalance controlado', 'platform'),
('engine.rebalance.last_completed_pod_name', '', 'Pod do último handoff concluído de rebalance controlado', 'platform'),
('engine.rebalance.last_completed_at', '', 'Timestamp UTC RFC3339 do último handoff concluído de rebalance controlado', 'platform'),
('engine.rebalance.last_completed_by', '', 'Origem operacional que concluiu o último handoff de rebalance controlado', 'platform');
