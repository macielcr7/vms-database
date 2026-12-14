package mysql

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

const qualityHours = 30 * 24

// Do not inherit totals on wraparound or after moving a camera to a new
// channel. Assignment order matters: update the identity columns last.
const sameQualityHour = "(hour_start = VALUES(hour_start) AND dvr_id = VALUES(dvr_id) AND channel = VALUES(channel))"

const storeQualityHour = `
INSERT INTO system_camera_video_quality_hours (
  camera_id, hour_slot, dvr_id, channel, hour_start, first_sample_at, observed_at,
  valid_count, no_video_count, frozen_count, total_dropped_packets,
  video_state, profile, mode, fps, bitrate_kbps, dropped_packets, window_ms
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  valid_count = IF(` + sameQualityHour + `, valid_count, 0) + VALUES(valid_count),
  no_video_count = IF(` + sameQualityHour + `, no_video_count, 0) + VALUES(no_video_count),
  frozen_count = IF(` + sameQualityHour + `, frozen_count, 0) + VALUES(frozen_count),
  total_dropped_packets = IF(` + sameQualityHour + `, total_dropped_packets, 0) + VALUES(total_dropped_packets),
  first_sample_at = IF(` + sameQualityHour + `, first_sample_at, VALUES(first_sample_at)),
  observed_at = VALUES(observed_at), video_state = VALUES(video_state),
  profile = VALUES(profile), mode = VALUES(mode), fps = VALUES(fps), bitrate_kbps = VALUES(bitrate_kbps),
  dropped_packets = VALUES(dropped_packets), window_ms = VALUES(window_ms),
  hour_start = VALUES(hour_start), dvr_id = VALUES(dvr_id), channel = VALUES(channel)`

func recordCameraQuality(ctx context.Context, tx *mysqldb.Tx, s portssystem.DeviceSignal, at time.Time) error {
	hour := at.Truncate(time.Hour)
	slot := hour.Unix() / 3600 % qualityHours
	q := s.Quality
	_, err := tx.ExecContext(ctx, storeQualityHour,
		*s.CameraID, slot, s.DvrID, *s.Channel, hour, at, at,
		q.State == domainsystem.VideoOK, q.State == domainsystem.VideoAbsent, q.State == domainsystem.VideoFrozen, q.DroppedPackets,
		q.State, q.Profile, q.Mode, q.FPS, q.BitrateKbps, q.DroppedPackets, q.WindowMS)
	return err
}

// A partial hour cannot be prorated safely. Omit buckets whose first and
// last samples straddle either requested boundary and signal that omission.
// The primary key bounds this query to 720 rows even for an unbounded range.
func (r *Repository) readCameraQuality(ctx context.Context, w portssystem.DeviceWindow, out *portssystem.DeviceAvailability) error {
	var start, end any
	if w.StartAt != nil {
		start = w.StartAt.UTC()
	}
	if w.EndAt != nil {
		end = w.EndAt.UTC()
	}
	err := r.db.QueryRowContext(ctx, `
SELECT COALESCE(SUM(IF(in_window, valid_count, 0)), 0),
       COALESCE(SUM(IF(in_window, no_video_count, 0)), 0),
       COALESCE(SUM(IF(in_window, frozen_count, 0)), 0),
       COALESCE(SUM(IF(in_window, total_dropped_packets, 0)), 0),
       COALESCE(MAX(NOT in_window), 0) OR COALESCE(? < DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m-%d %H:00:00') - INTERVAL 719 HOUR, 0)
FROM (
  SELECT h.valid_count, h.no_video_count, h.frozen_count, h.total_dropped_packets,
         ((? IS NULL OR h.first_sample_at >= ?) AND (? IS NULL OR h.observed_at <= ?)) AS in_window
  FROM system_camera_video_quality_hours h
  JOIN cameras c ON c.id = h.camera_id AND c.dvr_id = h.dvr_id AND c.channel = h.channel
  WHERE h.camera_id = ? AND TIMESTAMPDIFF(HOUR, h.hour_start, UTC_TIMESTAMP()) < 720
    AND (? IS NULL OR h.observed_at >= ?) AND (? IS NULL OR h.first_sample_at <= ?)
) sampled`, start, start, start, end, end, w.ResourceID, start, start, end, end).Scan(
		&out.ValidSampleCount, &out.NoVideoCount, &out.FrozenCount, &out.DroppedPackets, &out.QualityPartial)
	if err != nil {
		return err
	}
	out.SampleCount = out.ValidSampleCount + out.NoVideoCount + out.FrozenCount
	if out.SampleCount > 0 {
		percent := 100 * float64(out.ValidSampleCount) / float64(out.SampleCount)
		out.SampledAvailabilityPercent = &percent
	}
	return nil
}
