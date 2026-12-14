package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

const maxObservations = 1500
const maxGapBytes = 512 << 10

type coverageRow struct {
	item                  ports.CoverageObservation
	at, checkedAt, nextAt sql.NullTime
	reason                string
	historyID             uint64
	gapBytes              int
	raw                   []byte
}

// One snapshot query. The current camera, channel and tenant must still
// match the captured origin, even when the schedule has since been edited.
func (r *Repository) ListCoverage(ctx context.Context, f ports.CoverageFilter) (ports.CoverageReport, error) {
	// Every sort uses keys and lengths only. Project names and gap payloads
	// after the limits so large JSON values cannot exhaust the sort buffer.
	const selectOccurrences = `
WITH occurrences AS (
    SELECT r.schedule_id, r.scheduled_start
    FROM recording_schedule_runs r
    JOIN cameras c ON c.id=r.coverage_camera_id AND c.channel=r.coverage_channel
    JOIN dvrs d ON d.id=r.coverage_dvr_id AND c.dvr_id=d.id AND d.condominium_id <=> r.coverage_condominium_id
    WHERE r.scheduled_start>=? AND r.scheduled_start<? AND r.scheduled_end>r.scheduled_start
      AND (?=0 OR d.condominium_id=?) AND (?=0 OR d.id=?) AND (?=0 OR c.id=?)`
	const joinHistory = `
    ORDER BY r.scheduled_start DESC, r.schedule_id DESC LIMIT ?
), page_keys AS (
    SELECT s.schedule_id, s.scheduled_start, h.id AS history_id
    FROM occurrences s
    LEFT JOIN recording_coverage_history h ON h.schedule_id=s.schedule_id AND h.scheduled_start=s.scheduled_start`
	const projectRows = `
    ORDER BY s.scheduled_start DESC, s.schedule_id DESC, h.id DESC LIMIT ?
), page_sizes AS (
    SELECT k.*, COALESCE(OCTET_LENGTH(h.gaps),0) AS gap_bytes
    FROM page_keys k
    LEFT JOIN recording_coverage_history h ON h.id=k.history_id
    LIMIT ?
), ranked AS (
    SELECT k.*, ROW_NUMBER() OVER coverage_order AS row_position,
           SUM(k.gap_bytes) OVER coverage_order AS total_gap_bytes
    FROM page_sizes k
    WINDOW coverage_order AS (ORDER BY k.scheduled_start DESC, k.schedule_id DESC, k.history_id DESC)
)
SELECT k.schedule_id, k.scheduled_start, r.scheduled_end,
       COALESCE(d.condominium_id,0), COALESCE(o.name,''), d.id, d.name, c.id, c.name,
       COALESCE(h.state, IF(r.coverage_check_at IS NULL,'unknown','pending')), h.observed_at,
       CASE WHEN k.row_position<=? AND k.total_gap_bytes<=? THEN h.gaps END,
       COALESCE(r.recovery_reason,''), r.recovery_checked_at, r.recovery_next_at,
       COALESCE(k.history_id,0), k.gap_bytes, k.row_position
FROM ranked k
JOIN recording_schedule_runs r ON r.schedule_id=k.schedule_id AND r.scheduled_start=k.scheduled_start
JOIN cameras c ON c.id=r.coverage_camera_id
JOIN dvrs d ON d.id=r.coverage_dvr_id
LEFT JOIN condominiums o ON o.id=d.condominium_id
LEFT JOIN recording_coverage_history h ON h.id=k.history_id`

	limit := maxObservations
	if f.PageSize > 0 {
		limit = int(f.PageSize)
	}
	occurrenceLimit := limit + 1
	args := []any{f.From.UTC(), f.To.UTC(),
		f.CondominiumID, f.CondominiumID, f.DvrID, f.DvrID, f.CameraID, f.CameraID}
	query := selectOccurrences
	if f.After != nil {
		start := f.After.Start.UTC()
		query += ` AND (r.scheduled_start<? OR (r.scheduled_start=? AND r.schedule_id<=?))`
		// The cursor's occurrence can contribute no rows once the join applies
		// the history cutoff. Allow one extra occurrence for that case.
		occurrenceLimit++
		args = append(args, start, start, f.After.ScheduleID)
		query += joinHistory + ` WHERE (s.scheduled_start<>? OR s.schedule_id<>? OR h.id<?)`
		args = append(args, occurrenceLimit, start, f.After.ScheduleID, f.After.HistoryID)
	} else {
		query += joinHistory
		args = append(args, occurrenceLimit)
	}
	query += projectRows
	args = append(args, limit+1, limit+1, limit, maxGapBytes)
	var out ports.CoverageReport
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	// The final lookup has no SQL sort. Restore the order by the position
	// assigned before payloads were joined.
	// Allocate only a small index for the page. An empty report should
	// not reserve 1,501 full observations.
	var ordered []*coverageRow
	count := 0
	for rows.Next() {
		if ordered == nil {
			ordered = make([]*coverageRow, limit+1)
		}
		row := new(coverageRow)
		var position int
		item := &row.item
		if err := rows.Scan(&item.ScheduleID, &item.Start, &item.End,
			&item.CondominiumID, &item.CondominiumName, &item.DvrID, &item.DvrName,
			&item.CameraID, &item.CameraName, &item.State, &row.at, &row.raw, &row.reason,
			&row.checkedAt, &row.nextAt, &row.historyID, &row.gapBytes, &position); err != nil {
			return ports.CoverageReport{}, err
		}
		if position < 1 || position > len(ordered) || ordered[position-1] != nil {
			return ports.CoverageReport{}, fmt.Errorf("invalid coverage row position %d", position)
		}
		ordered[position-1] = row
		count++
	}
	if err := rows.Err(); err != nil {
		return ports.CoverageReport{}, err
	}
	if count == 0 {
		return out, nil
	}
	out.Items = make([]ports.CoverageObservation, 0, min(count, limit))
	size := 0
	var last ports.CoverageCursor
	if f.After != nil {
		last = *f.After
	}
	for _, row := range ordered[:count] {
		if row == nil {
			return ports.CoverageReport{}, fmt.Errorf("missing coverage row position")
		}
		if len(out.Items) == limit && f.PageSize > 0 {
			// The lookahead row is outside this page and its gaps do not use this page's budget.
			out.Next = &last
			break
		}
		if len(out.Items) == limit || row.gapBytes > maxGapBytes {
			return ports.CoverageReport{Truncated: true}, nil
		}
		size += row.gapBytes
		if size > maxGapBytes {
			if f.PageSize == 0 {
				return ports.CoverageReport{Truncated: true}, nil
			}
			out.Next = &last
			break
		}
		item := row.item
		item.ObservedAt = row.at.Time
		// Rows are contiguous by occurrence, newest observation first. Never
		// retroactively attribute today's admission decision to older gaps.
		first := last.ScheduleID != item.ScheduleID || !last.Start.Equal(item.Start)
		if first && row.reason != "" && row.checkedAt.Valid && item.State != "covered" && item.State != "recovered" {
			item.RecoveryReason, item.RecoveryCheckedAt, item.RecoveryNextAt = row.reason, row.checkedAt.Time, row.nextAt.Time
		}
		if row.gapBytes > 0 {
			if err := json.Unmarshal(row.raw, &item.Gaps); err != nil {
				return ports.CoverageReport{}, err
			}
		}
		out.Items = append(out.Items, item)
		last = ports.CoverageCursor{Start: item.Start, ScheduleID: item.ScheduleID, HistoryID: row.historyID}
	}
	return out, nil
}
