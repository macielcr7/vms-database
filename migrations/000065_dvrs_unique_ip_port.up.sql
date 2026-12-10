ALTER TABLE dvrs
  DROP INDEX ip_address,
  ADD UNIQUE KEY uniq_dvrs_ip_address_port (ip_address, port);
