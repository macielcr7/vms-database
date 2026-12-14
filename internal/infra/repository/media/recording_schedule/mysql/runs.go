package mysql

import (
	"context"
	"fmt"
	"strings"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

const maxRunsPerSchedule = 32

// The primary key is (schedule_id, scheduled_start). A bounded lateral
// lookup per page item avoids both N+1 round trips and a global sort of
// every occurrence. One extra row per schedule signals truncation.
func (r *Repository) loadScheduleRuns(ctx context.Context, filter portsmedia.RecordingScheduleListFilter, items []domainmedia.RecordingSchedule) error {
	from, to := filter.Window.WholeSecondBounds()
	if from.Before(filter.Window.From) {
		// Starts are instants rather than intervals. Round the lower bound up.
		from = from.Add(time.Second)
	}
	args := []any{from, to, maxRunsPerSchedule + 1, filter.CameraID, filter.CondominiumID, filter.CondominiumID}
	page := make(map[uint64]*domainmedia.RecordingSchedule, len(items))
	for i := range items {
		page[items[i].ID] = &items[i]
		args = append(args, items[i].ID)
	}
	query := fmt.Sprintf(`
SELECT s.id, occurrence.scheduled_start, COALESCE(rec.id, 0),
       COALESCE(occurrence.outcome, ''), COALESCE(occurrence.outcome_reason, '')
FROM recording_schedules s
JOIN cameras c ON c.id = s.camera_id AND c.dvr_id = s.dvr_id
JOIN dvrs d ON d.id = s.dvr_id
JOIN LATERAL (
    SELECT scheduled_start, recording_id, outcome, outcome_reason
    FROM recording_schedule_runs
    WHERE schedule_id = s.id AND scheduled_start >= ? AND scheduled_start < ?
    ORDER BY scheduled_start DESC LIMIT ?
) occurrence ON TRUE
LEFT JOIN recordings rec ON rec.id = occurrence.recording_id AND rec.schedule_id = s.id
    AND rec.camera_id = s.camera_id AND rec.dvr_id = s.dvr_id
WHERE s.camera_id = ? AND (? = 0 OR d.condominium_id = ?) AND s.id IN (%s)
ORDER BY s.id, occurrence.scheduled_start DESC`, strings.Repeat("?,", len(items)-1)+"?")
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var scheduleID uint64
		var run domainmedia.RecordingScheduleRun
		if err := rows.Scan(&scheduleID, &run.ScheduledStart, &run.RecordingID, &run.Outcome, &run.OutcomeReason); err != nil {
			return err
		}
		item := page[scheduleID]
		if item == nil {
			return fmt.Errorf("schedule occurrence outside the requested page")
		}
		if len(item.Runs) == maxRunsPerSchedule {
			item.RunsTruncated = true
			continue
		}
		// The scheduler can persist free-form reasons. Only expose documented
		// codes, never arbitrary text from a worker.
		switch run.OutcomeReason {
		case "occurrence_missed", "camera_not_recordable", "recording_resolved", "recovered_outcome",
			"legacy_started", "legacy_completed", "legacy_recording_ambiguous", "legacy_recording":
		default:
			run.OutcomeReason = ""
		}
		item.Runs = append(item.Runs, run)
	}
	return rows.Err()
}
