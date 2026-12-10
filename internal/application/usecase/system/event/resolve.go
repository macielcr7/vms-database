package event

import (
	"context"
	"fmt"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type ResolveInput struct {
	EventID uint64
}

type ResolveOutput struct {
	Event   domainsystem.Event
	Updated bool
}

type ResolveUseCase struct {
	Repo portssystem.SystemEventRepository
	Now  func() time.Time
}

func (uc ResolveUseCase) Execute(ctx context.Context, in ResolveInput) (ResolveOutput, error) {
	if uc.Repo == nil {
		return ResolveOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.EventID == 0 {
		return ResolveOutput{}, fmt.Errorf("%w: event_id is required", ErrInvalidInput)
	}

	now := time.Now().UTC()
	if uc.Now != nil {
		now = uc.Now().UTC()
	}

	item, updated, err := uc.Repo.ResolveEvent(ctx, in.EventID, portssystem.ResolveEventParams{
		ResolvedAt: now,
	})
	if err != nil {
		return ResolveOutput{}, err
	}
	return ResolveOutput{Event: item, Updated: updated}, nil
}
