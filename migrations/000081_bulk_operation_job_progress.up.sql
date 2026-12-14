ALTER TABLE bulk_operation_jobs
  ADD COLUMN transactional_progress BOOLEAN NOT NULL DEFAULT FALSE;
