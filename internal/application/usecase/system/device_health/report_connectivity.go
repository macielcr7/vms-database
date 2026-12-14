package devicehealth

import (
	"context"
	"fmt"
	"math"
	"time"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

// ReportConnectivityUseCase accepts fresh observations from the engine only.
type ReportConnectivityUseCase struct {
	Repo              portssystem.DeviceConnectivityRepository
	OpenedNotifier    portnotification.AlertNotifier
	EscalatedNotifier portnotification.EscalatedAlertNotifier
	ResolvedNotifier  portnotification.ResolvedAlertNotifier
	Now               func() time.Time
}

// Execute dispatches alert transitions only after commit.
func (uc ReportConnectivityUseCase) Execute(ctx context.Context, in portssystem.DeviceSignal) (uint32, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("device connectivity repository is required")
	}
	if in.DvrID == 0 || (in.CameraID == nil) != (in.Channel == nil) ||
		(in.CameraID != nil && (*in.CameraID == 0 || *in.Channel > math.MaxInt32)) {
		return 0, fmt.Errorf("%w: expected dvr_id and optionally both camera_id and channel", ErrInvalidInput)
	}
	if in.Quality != nil && (in.CameraID == nil || !in.Quality.IsValid()) {
		return 0, fmt.Errorf("%w: invalid camera quality measurement", ErrInvalidInput)
	}
	now := time.Now()
	if uc.Now != nil {
		now = uc.Now()
	}
	if in.ObservedAt.IsZero() || in.ObservedAt.After(now) || now.Sub(in.ObservedAt) > 90*time.Second {
		return 0, fmt.Errorf("%w: observed_at must be within the past 90 seconds", ErrInvalidInput)
	}
	changes, err := uc.Repo.ReportDeviceConnectivity(ctx, in)
	if err != nil {
		return 0, err
	}
	if changes.Opened != nil && uc.OpenedNotifier != nil {
		uc.OpenedNotifier.NotifyAlertOpened(ctx, *changes.Opened)
	}
	if changes.Escalated != nil && uc.EscalatedNotifier != nil {
		uc.EscalatedNotifier.NotifyAlertEscalated(ctx, *changes.Escalated)
	}
	if uc.ResolvedNotifier != nil {
		for _, alert := range changes.Resolved {
			uc.ResolvedNotifier.NotifyAlertResolved(ctx, alert)
		}
	}
	return uint32(len(changes.Resolved)), nil
}
