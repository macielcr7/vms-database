package mysql

import (
	"context"
	"database/sql"
	"strings"

	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

// DeviceAvailability counts one incident per alert, even if the SDK retries thousands of times.
// The alert row also captures older resolutions that had no matching device health event.
func (r *Repository) DeviceAvailability(ctx context.Context, window portssystem.DeviceWindow) (portssystem.DeviceAvailability, error) {
	var out portssystem.DeviceAvailability
	kind := "DVR_OFFLINE"
	if window.ResourceType == "camera" {
		kind = "CAMERA_OFFLINE"
	}
	args := make([]any, 0, 15)
	// The date column is selected only by the fixed expressions below.
	where := func(column string) string {
		args = append(args, window.ResourceType, window.ResourceID, kind)
		var b strings.Builder
		b.WriteString(" WHERE resource_type = ? AND resource_id = ? AND alert_type = ?")
		if window.StartAt != nil {
			b.WriteString(" AND " + column + " >= ?")
			args = append(args, window.StartAt.UTC())
		}
		if window.EndAt != nil {
			b.WriteString(" AND " + column + " <= ?")
			args = append(args, window.EndAt.UTC())
		}
		return b.String()
	}
	query := `
SELECT openings.total, retries.total, closures.total, closures.mean_seconds,
       openings.latest, retries.latest, closures.latest
FROM (
 SELECT COUNT(*) AS total, MAX(created_at) AS latest
 FROM system_alerts` + where("created_at") + `
) openings CROSS JOIN (
 SELECT COUNT(*) AS total, MAX(occurred_at) AS latest
 FROM system_device_health_events` + where("occurred_at") + ` AND event_type = 'repeated'
) retries CROSS JOIN (
 SELECT COUNT(*) AS total, MAX(resolved_at) AS latest,
        AVG(CASE WHEN resolved_at >= created_at THEN TIMESTAMPDIFF(SECOND, created_at, resolved_at) END) AS mean_seconds
 FROM system_alerts` + where("resolved_at") + ` AND resolved = 1 AND resolved_at IS NOT NULL
) closures`
	var opening, retry, resolution sql.NullTime
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&out.IncidentCount, &out.RepeatCount, &out.ResolvedCount,
		&out.MeanResolutionSeconds, &opening, &retry, &resolution); err != nil {
		return portssystem.DeviceAvailability{}, err
	}
	if retry.Valid && (!opening.Valid || retry.Time.After(opening.Time)) {
		opening = retry
	}
	if opening.Valid {
		at := opening.Time.UTC()
		out.LastFailureAt = &at
	}
	if resolution.Valid {
		at := resolution.Time.UTC()
		out.LastResolutionAt = &at
	}
	if window.ResourceType == "camera" {
		if err := r.readCameraQuality(ctx, window, &out); err != nil {
			return portssystem.DeviceAvailability{}, err
		}
	}
	return out, nil
}
