package event

import (
	"context"
	"fmt"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type AcknowledgeInput struct {
	EventID        uint64
	AcknowledgedBy *uint64
}

type AcknowledgeOutput struct {
	Event   domainsystem.Event
	Updated bool
}

type AcknowledgeUseCase struct {
	Repo portssystem.SystemEventRepository
	Now  func() time.Time
}

func (uc AcknowledgeUseCase) Execute(ctx context.Context, in AcknowledgeInput) (AcknowledgeOutput, error) {
	if uc.Repo == nil {
		return AcknowledgeOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.EventID == 0 {
		return AcknowledgeOutput{}, fmt.Errorf("%w: event_id is required", ErrInvalidInput)
	}
	if in.AcknowledgedBy != nil && *in.AcknowledgedBy == 0 {
		return AcknowledgeOutput{}, fmt.Errorf("%w: acknowledged_by must be > 0", ErrInvalidInput)
	}

	now := time.Now().UTC()
	if uc.Now != nil {
		now = uc.Now().UTC()
	}

	item, updated, err := uc.Repo.AcknowledgeEvent(ctx, in.EventID, portssystem.AcknowledgeEventParams{
		AcknowledgedBy: in.AcknowledgedBy,
		AcknowledgedAt: now,
	})
	if err != nil {
		return AcknowledgeOutput{}, err
	}
	return AcknowledgeOutput{Event: item, Updated: updated}, nil
}
