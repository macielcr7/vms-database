package alert

import (
	"context"
	"fmt"
	"time"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type AcknowledgeInput struct {
	AlertID        uint64
	AcknowledgedBy *uint64
}

type AcknowledgeOutput struct {
	Alert   domainsystem.Alert
	Updated bool
}

type AcknowledgeUseCase struct {
	Repo                 portssystem.SystemAlertRepository
	AcknowledgedNotifier portnotification.AcknowledgedAlertNotifier
	Now                  func() time.Time
}

func (uc AcknowledgeUseCase) Execute(ctx context.Context, in AcknowledgeInput) (AcknowledgeOutput, error) {
	if uc.Repo == nil {
		return AcknowledgeOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.AlertID == 0 {
		return AcknowledgeOutput{}, fmt.Errorf("%w: alert_id is required", ErrInvalidInput)
	}
	if in.AcknowledgedBy != nil && *in.AcknowledgedBy == 0 {
		return AcknowledgeOutput{}, fmt.Errorf("%w: acknowledged_by must be > 0", ErrInvalidInput)
	}
	now := time.Now().UTC()
	if uc.Now != nil {
		now = uc.Now().UTC()
	}
	alert, updated, err := uc.Repo.Acknowledge(ctx, in.AlertID, portssystem.AcknowledgeAlertParams{
		AcknowledgedBy: in.AcknowledgedBy,
		AcknowledgedAt: now,
	})
	if err != nil {
		return AcknowledgeOutput{}, err
	}
	if updated && uc.AcknowledgedNotifier != nil {
		uc.AcknowledgedNotifier.NotifyAlertAcknowledged(ctx, alert)
	}
	return AcknowledgeOutput{Alert: alert, Updated: updated}, nil
}
