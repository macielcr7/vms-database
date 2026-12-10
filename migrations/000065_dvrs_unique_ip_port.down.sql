ALTER TABLE dvrs
  DROP INDEX uniq_dvrs_ip_address_port,
  ADD UNIQUE KEY ip_address (ip_address);
