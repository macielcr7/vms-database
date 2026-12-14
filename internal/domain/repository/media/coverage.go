package media

import (
	"context"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type CoverageFilter struct {
	From, To                       time.Time
	CondominiumID, DvrID, CameraID uint64
	PageSize                       uint32
	After                          *CoverageCursor
}

// CoverageCursor locates the last observation in a page. HistoryID is zero for an occurrence without history.
type CoverageCursor struct {
	Start                 time.Time
	ScheduleID, HistoryID uint64
}

type CoverageObservation struct {
	ScheduleID, CondominiumID, DvrID, CameraID                uint64
	CondominiumName, DvrName, CameraName, State               string
	RecoveryReason                                            string
	Start, End, ObservedAt, RecoveryCheckedAt, RecoveryNextAt time.Time
	Gaps                                                      []domain.CoverageGap
}

type CoverageReport struct {
	Items     []CoverageObservation
	Truncated bool
	Next      *CoverageCursor
}

type CoverageRepository interface {
	ListCoverage(context.Context, CoverageFilter) (CoverageReport, error)
}
