package devicehealth

import (
	"context"
	"errors"
	"time"

	notification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

// ErrReceptionUnavailable means that persistence for this optional signal is not wired.
var ErrReceptionUnavailable = errors.New("reception storage unavailable")

// ReportReceptionUseCase validates a bounded batch and notifies only after commit.
type ReportReceptionUseCase struct {
	Repo             ports.ReceptionWriter
	OpenedNotifier   notification.AlertNotifier
	ResolvedNotifier notification.ResolvedAlertNotifier
	Now              func() time.Time
}

func (uc ReportReceptionUseCase) Execute(ctx context.Context, userID, scope uint64, items []domain.ReceptionSample) (uint32, error) {
	if uc.Repo == nil {
		return 0, ErrReceptionUnavailable
	}
	if userID == 0 || len(items) == 0 || len(items) > domain.MaxReceptionBatch {
		return 0, ErrInvalidInput
	}
	now := time.Now()
	if uc.Now != nil {
		now = uc.Now()
	}
	seen := make(map[uint64]bool, len(items))
	for _, item := range items {
		if !item.ValidAt(now) || seen[item.SessionID] {
			return 0, ErrInvalidInput
		}
		seen[item.SessionID] = true
	}
	changes, err := uc.Repo.ReportVideoReception(ctx, userID, scope, items)
	if err != nil {
		return 0, err
	}
	if uc.OpenedNotifier != nil {
		for _, a := range changes.Opened {
			uc.OpenedNotifier.NotifyAlertOpened(ctx, a)
		}
	}
	if uc.ResolvedNotifier != nil {
		for _, a := range changes.Resolved {
			uc.ResolvedNotifier.NotifyAlertResolved(ctx, a)
		}
	}
	return changes.Accepted, nil
}
