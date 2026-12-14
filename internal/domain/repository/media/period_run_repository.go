package media

import (
	"context"
	"time"
)

// PeriodRun contains the state protected by a period-recording claim.
type PeriodRun struct {
	Acquired                      bool
	ReplayProvenUnstarted         bool
	AutoRecoveryChannel           *uint32
	PeriodStatus                  string
	ID, DvrID, CameraID, UserID   uint64
	StartTime, EndTime, ReleaseAt time.Time
	ReplaySessionID               uint64
	ReplayFilePath, ReplayStatus  string
}

type DuePeriodRuns struct {
	IDs                 []uint64
	OldestDueAgeSeconds uint64
}

type PeriodRunRepository interface {
	ListDuePeriodRuns(context.Context, uint32) (DuePeriodRuns, error)
	SchedulePeriodRun(context.Context, uint64) (bool, error)
	ClaimPeriodRun(context.Context, uint64, string, uint32) (PeriodRun, error)
	FinishPeriodRun(context.Context, uint64, string, uint64, bool, bool, string) (bool, error)
}
