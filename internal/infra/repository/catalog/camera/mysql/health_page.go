package mysql

import (
	"context"
	"database/sql"
	"strings"

	"github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

// ListHealthPage retrieves cameras for a bounded group of DVRs in camera ID order.
func (r *Repository) ListHealthPage(ctx context.Context, dvrIDs []uint64, page portscatalog.HealthPage) ([]catalog.Camera, error) {
	if len(dvrIDs) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(dvrIDs)+4)
	for _, id := range dvrIDs {
		args = append(args, id)
	}
	args = append(args, page.AfterID, page.CondominiumID, page.CondominiumID, page.Limit)
	query := `SELECT c.id, c.dvr_id, c.channel, c.name, c.model, c.status,
       c.recording_enabled, c.streaming_enabled, c.continuous_stream_enabled
FROM cameras c JOIN dvrs d ON d.id = c.dvr_id
WHERE c.dvr_id IN (` + strings.TrimSuffix(strings.Repeat("?,", len(dvrIDs)), ",") + `)
  AND c.id > ? AND (? = 0 OR d.condominium_id IS NULL OR d.condominium_id = 0 OR d.condominium_id = ?)
ORDER BY c.id ASC LIMIT ?`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.Camera, 0, page.Limit)
	for rows.Next() {
		var c catalog.Camera
		var model, status sql.NullString
		var recording, streaming, continuous sql.NullBool
		if err := rows.Scan(&c.ID, &c.DvrID, &c.Channel, &c.Name, &model, &status, &recording, &streaming, &continuous); err != nil {
			return nil, err
		}
		c.Model, c.Status = model.String, status.String
		c.RecordingEnabled, c.StreamingEnabled, c.ContinuousStreamEnabled = recording.Bool, streaming.Bool, continuous.Bool
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

var _ portscatalog.CameraHealthPageRepository = (*Repository)(nil)
