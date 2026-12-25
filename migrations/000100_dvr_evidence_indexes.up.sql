-- Evidence can outlive its original camera. A DVR transfer must check for
-- retained evidence by DVR without locking unrelated media.
ALTER TABLE media_snapshots ADD INDEX idx_media_snapshots_dvr (dvr_id);
ALTER TABLE media_clips ADD INDEX idx_media_clips_dvr (dvr_id);
ALTER TABLE media_exports ADD INDEX idx_media_exports_dvr (dvr_id);
