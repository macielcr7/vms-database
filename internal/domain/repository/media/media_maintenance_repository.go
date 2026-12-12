package media

import (
	"context"
	"time"
)

const MaxMediaMaintenancePageSize uint32 = 500

type MaintenanceKind string

const (
	MaintenanceRecording MaintenanceKind = "recording"
	MaintenanceReplay    MaintenanceKind = "replay"
)

type ConversionObservation struct {
	MediaID        uint64
	Status         string
	Generation     uint64
	StartedAt      time.Time
	LeaseExpiresAt time.Time
}

type ConversionReconcileCandidate struct {
	Observation     ConversionObservation
	SourceFilePath  string
	TargetFilePath  string
	SourceFrameRate string
}

// ConversionReconcileOptions selects work beyond queued jobs and expired leases.
type ConversionReconcileOptions struct {
	IncludePending          bool
	IncludeCompletedCleanup bool
}

type MaintenancePage[T any] struct {
	Items                   []T
	OldestBacklogAgeSeconds uint64
}

type RetentionCursor struct {
	ReadyAtUnixSeconds uint64
	MediaID            uint64
}

type RetentionCandidate struct {
	ReadyAtUnixSeconds   uint64
	MediaID              uint64
	ConversionStatus     string
	ConversionGeneration uint64
	Attempt              uint64
}

type RetentionReservation struct {
	Attempt          uint64
	OriginalFilePath string
	Mp4FilePath      string
}

type MediaMaintenanceRepository interface {
	ListConversionReconcileCandidates(ctx context.Context, kind MaintenanceKind, options ConversionReconcileOptions, afterID uint64, limit uint32) (MaintenancePage[ConversionReconcileCandidate], error)
	PrepareConversionReconcile(ctx context.Context, kind MaintenanceKind, observed ConversionObservation, queue bool) (generation uint64, applied bool, err error)
	ListRetentionCandidates(ctx context.Context, kind MaintenanceKind, defaultRetentionDays uint32, after RetentionCursor, limit uint32) (MaintenancePage[RetentionCandidate], error)
	ReserveRetention(ctx context.Context, kind MaintenanceKind, defaultRetentionDays uint32, observed RetentionCandidate) (RetentionReservation, error)
	FinishRetention(ctx context.Context, kind MaintenanceKind, mediaID uint64, attempt uint64) (bool, error)
}
