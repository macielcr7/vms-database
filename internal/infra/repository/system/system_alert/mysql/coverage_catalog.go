package mysql

import (
	"context"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// A truncated catalog can prove coverage, but never a precise gap.
const maxCoverageMedia = 1024

type coverageCatalog struct {
	items                      []domain.CoverageMedia
	pending, truncated, repair bool
}

func (run occurrence) readMedia(ctx context.Context, tx *mysqldb.Tx) (coverageCatalog, error) {
	var c coverageCatalog
	// Both catalog branches have an index on (camera_id, end_time, start_time).
	// A recording without an end can defer a warning but cannot prove coverage.
	rows, err := tx.QueryContext(ctx, `
(SELECT start_time, COALESCE(end_time,start_time), COALESCE(captured_duration_ms,0),
 COALESCE(mp4_duration_seconds,0),
 (status='completed' AND conversion_status='completed' AND COALESCE(mp4_file_path,'')<>'' AND COALESCE(mp4_file_size,0)>0),
 (status IN ('pending','processing') OR (status='completed' AND conversion_status IN ('pending','queued','converting'))),
 (retention_attempt > 0 OR EXISTS(SELECT 1 FROM system_alerts a
   WHERE a.resource_type='recording' AND a.resource_id=recordings.id AND a.source='vms-convert'
   AND a.alert_type IN ('MEDIA_MISSING','STORAGE_WARNING') AND a.resolved=0))
 FROM recordings WHERE camera_id=? AND dvr_id=? AND start_time<?
 AND (end_time>? OR (end_time IS NULL AND status IN ('pending','processing'))) LIMIT ?)
UNION ALL
(SELECT start_time, COALESCE(end_time,start_time), 0, COALESCE(mp4_duration_seconds,0),
 (COALESCE(status,'')='completed' AND conversion_status='completed' AND COALESCE(mp4_file_path,'')<>'' AND COALESCE(mp4_file_size,0)>0),
 (COALESCE(status,'') IN ('pending','downloading') OR (COALESCE(status,'')='completed' AND conversion_status IN ('pending','queued','converting'))),
 (retention_attempt > 0 OR EXISTS(SELECT 1 FROM system_alerts a
   WHERE a.resource_type='replay' AND a.resource_id=replay_sessions.id AND a.source='vms-convert'
   AND a.alert_type IN ('MEDIA_MISSING','STORAGE_WARNING') AND a.resolved=0))
 FROM replay_sessions WHERE camera_id=? AND dvr_id=? AND start_time<?
 AND (end_time>? OR (end_time IS NULL AND status IN ('pending','downloading'))) LIMIT ?)
LIMIT ?`,
		run.camera, run.dvr, run.end, run.start, maxCoverageMedia+1,
		run.camera, run.dvr, run.end, run.start, maxCoverageMedia+1, maxCoverageMedia+1)
	if err != nil {
		return c, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(c.items) == maxCoverageMedia {
			c.truncated = true
			break
		}
		var media domain.CoverageMedia
		var milliseconds int64
		var seconds float64
		var pending, repair bool
		if err = rows.Scan(&media.Start, &media.End, &milliseconds, &seconds, &media.Playable, &pending, &repair); err != nil {
			return c, err
		}
		c.pending = c.pending || pending
		if repair {
			c.repair = true
			media.Playable = false
		}
		media.Captured = time.Duration(milliseconds) * time.Millisecond
		media.Duration = time.Duration(seconds * float64(time.Second))
		c.items = append(c.items, media)
	}
	return c, rows.Err()
}
