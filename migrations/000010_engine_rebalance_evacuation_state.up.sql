INSERT INTO system_config (`key`, `value`, `description`, `category`) VALUES
('engine.rebalance.evacuation_engine_id', '', 'Engine alvo da evacuação operacional de rebalance controlado', 'platform'),
('engine.rebalance.evacuation_pod_name', '', 'Pod alvo da evacuação operacional de rebalance controlado', 'platform'),
('engine.rebalance.evacuation_started_at', '', 'Timestamp UTC RFC3339 do início da evacuação operacional de rebalance controlado', 'platform'),
('engine.rebalance.evacuation_requested_by', '', 'Origem operacional que abriu a evacuação de rebalance controlado', 'platform');
