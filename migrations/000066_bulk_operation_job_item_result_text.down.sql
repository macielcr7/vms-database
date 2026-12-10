ALTER TABLE bulk_operation_job_items
  MODIFY COLUMN result_message VARCHAR(500) NOT NULL DEFAULT '';
