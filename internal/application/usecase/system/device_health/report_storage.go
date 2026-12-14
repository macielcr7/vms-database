package devicehealth

import (
	"context"
	"fmt"
	"time"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

// ReportStorageUseCase validates a fresh DVR storage observation.
type ReportStorageUseCase struct {
	Repo             portssystem.DeviceStorageRepository
	OpenedNotifier   portnotification.AlertNotifier
	ResolvedNotifier portnotification.ResolvedAlertNotifier
	Now              func() time.Time
}

// Execute records a valid storage observation for a DVR and its channels.
func (uc ReportStorageUseCase) Execute(ctx context.Context, in portssystem.DeviceStorageReport) (uint32, error) {
	if in.DvrID == 0 || !in.Storage.IsValid() {
		return 0, fmt.Errorf("%w: expected dvr_id and a valid storage state and disk counts", ErrInvalidInput)
	}
	now := time.Now()
	if uc.Now != nil {
		now = uc.Now()
	}
	at := in.Storage.ObservedAt
	if at.IsZero() || at.After(now) || now.Sub(at) > 90*time.Second {
		return 0, fmt.Errorf("%w: observed_at must be within the past 90 seconds", ErrInvalidInput)
	}
	if len(in.Channels) > domainsystem.MaxStorageChannels {
		return 0, fmt.Errorf("%w: too many storage channels", ErrInvalidInput)
	}
	seen := make(map[uint32]struct{}, len(in.Channels))
	for _, channel := range in.Channels {
		if channel.Channel > domainsystem.MaxStorageChannel {
			return 0, fmt.Errorf("%w: storage channel is out of range", ErrInvalidInput)
		}
		if _, duplicate := seen[channel.Channel]; duplicate {
			return 0, fmt.Errorf("%w: duplicate storage channel", ErrInvalidInput)
		}
		seen[channel.Channel] = struct{}{}
	}
	if uc.Repo == nil {
		return 0, fmt.Errorf("device storage repository is required")
	}
	changes, err := uc.Repo.ReportDeviceStorage(ctx, in)
	if err != nil {
		return 0, err
	}
	if uc.OpenedNotifier != nil {
		for _, alert := range changes.Opened {
			uc.OpenedNotifier.NotifyAlertOpened(ctx, alert)
		}
	}
	if uc.ResolvedNotifier != nil {
		for _, alert := range changes.Resolved {
			uc.ResolvedNotifier.NotifyAlertResolved(ctx, alert)
		}
	}
	return uint32(len(changes.Resolved)), nil
}
