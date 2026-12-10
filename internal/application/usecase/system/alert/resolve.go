package alert

import (
	"context"
	"fmt"
	"time"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type ResolveInput struct {
	AlertID uint64
}

type ResolveOutput struct {
	Alert   domainsystem.Alert
	Updated bool
}

type ResolveUseCase struct {
	Repo             portssystem.SystemAlertRepository
	ResolvedNotifier portnotification.ResolvedAlertNotifier
	Now              func() time.Time
}

func (uc ResolveUseCase) Execute(ctx context.Context, in ResolveInput) (ResolveOutput, error) {
	if uc.Repo == nil {
		return ResolveOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.AlertID == 0 {
		return ResolveOutput{}, fmt.Errorf("%w: alert_id is required", ErrInvalidInput)
	}
	now := time.Now().UTC()
	if uc.Now != nil {
		now = uc.Now().UTC()
	}
	alert, updated, err := uc.Repo.Resolve(ctx, in.AlertID, portssystem.ResolveAlertParams{ResolvedAt: now})
	if err != nil {
		return ResolveOutput{}, err
	}
	if updated && uc.ResolvedNotifier != nil {
		uc.ResolvedNotifier.NotifyAlertResolved(ctx, alert)
	}
	return ResolveOutput{Alert: alert, Updated: updated}, nil
}
