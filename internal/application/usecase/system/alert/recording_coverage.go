package alert

import (
	"context"
	"fmt"
	"time"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type RecordingCoverageUseCase struct {
	Repo             portssystem.RecordingCoverageRepository
	OpenedNotifier   portnotification.AlertNotifier
	ResolvedNotifier portnotification.ResolvedAlertNotifier
}

type RecordingCoverageSummary struct {
	Checked, Opened, Resolved, Deferred uint32
	RecoveryRequested, RecoveryDeferred uint32
}

func (uc RecordingCoverageUseCase) Execute(ctx context.Context, limit, graceSeconds uint32, policy domain.AutoRecoveryPolicy) (RecordingCoverageSummary, error) {
	var out RecordingCoverageSummary
	if !policy.Valid() || limit < 1 || limit > 100 || graceSeconds < 30 || graceSeconds > 3600 {
		return out, fmt.Errorf("%w: invalid batch limit or grace period", ErrInvalidInput)
	}
	if uc.Repo == nil {
		return out, fmt.Errorf("coverage repository unavailable")
	}
	if err := uc.Repo.RecordRecoveryRuntime(ctx, policy); err != nil {
		return out, fmt.Errorf("publish recovery runtime: %w", err)
	}
	for range limit {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		change, err := uc.Repo.CheckNextRecordingCoverage(ctx, time.Duration(graceSeconds)*time.Second, policy)
		if err != nil {
			return out, err
		}
		if !change.Checked {
			break
		}
		out.Checked++
		if change.RecoveryRequested {
			out.RecoveryRequested++
		}
		if change.RecoveryDeferred {
			out.RecoveryDeferred++
		}
		if change.Deferred {
			out.Deferred++
		}
		// Hooks run after the individual commit. Replaying a lost RPC response
		// cannot enqueue a second notification for the same transition.
		if change.Opened != nil {
			out.Opened++
			if uc.OpenedNotifier != nil {
				uc.OpenedNotifier.NotifyAlertOpened(ctx, *change.Opened)
			}
		}
		if change.Resolved != nil {
			out.Resolved++
			if uc.ResolvedNotifier != nil {
				uc.ResolvedNotifier.NotifyAlertResolved(ctx, *change.Resolved)
			}
		}
	}
	return out, nil
}
