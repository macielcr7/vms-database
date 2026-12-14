ALTER TABLE bulk_operation_job_items
  ADD INDEX idx_bulk_operation_job_items_cursor (job_id, id);
