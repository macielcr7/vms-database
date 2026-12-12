package media

import (
	"context"
	"errors"
	"time"
)

// ErrScheduleRunOwnership indicates the occurrence or attempt has changed.
var ErrScheduleRunOwnership = errors.New("schedule run ownership lost")

// ScheduleRunRef identifies an occurrence and one attempt to execute it.
type ScheduleRunRef struct {
	ScheduleID     uint64
	ScheduledStart time.Time
	AttemptToken   string
}

// ScheduleRunClaimStatus describes whether a caller can proceed with an occurrence.
type ScheduleRunClaimStatus string

const (
	ScheduleRunAcquired ScheduleRunClaimStatus = "acquired"
	ScheduleRunBusy     ScheduleRunClaimStatus = "busy"
	ScheduleRunStale    ScheduleRunClaimStatus = "stale"
)

// ScheduleRunOutcome is the durable result of an occurrence.
type ScheduleRunOutcome string

const (
	ScheduleRunStarted ScheduleRunOutcome = "started"
	ScheduleRunSkipped ScheduleRunOutcome = "skipped"
)

// ScheduleRunClaim describes the schedule snapshot used for the attempt.
type ScheduleRunClaim struct {
	Status         ScheduleRunClaimStatus
	DatabaseTime   time.Time
	LeaseExpiresAt time.Time
	ScheduledEnd   time.Time
	DvrID          uint64
	CameraID       uint64
	StartTime      string
	EndTime        string
	DaysOfWeek     []uint32
	Outcome        ScheduleRunOutcome
}

// PreparedScheduleRecording contains the durable recording assignment and current time budget.
type PreparedScheduleRecording struct {
	DatabaseTime    time.Time
	LeaseExpiresAt  time.Time
	RecordingID     uint64
	FilePath        string
	DurationSeconds uint32
	Outcome         ScheduleRunOutcome
}

// FinishScheduleRun persists an outcome and advances the cursor together.
type FinishScheduleRun struct {
	Ref     ScheduleRunRef
	Outcome ScheduleRunOutcome
	Reason  string
	NextRun time.Time
}

// ScheduleRunRepository coordinates recording occurrences and their short-lived ownership.
type ScheduleRunRepository interface {
	Claim(ctx context.Context, ref ScheduleRunRef) (ScheduleRunClaim, error)
	Prepare(ctx context.Context, ref ScheduleRunRef, retentionDays uint32) (PreparedScheduleRecording, error)
	Finish(ctx context.Context, in FinishScheduleRun) error
	Release(ctx context.Context, ref ScheduleRunRef) error
	InitializeCursor(ctx context.Context, scheduleID uint64, nextRun time.Time) (bool, error)
}
