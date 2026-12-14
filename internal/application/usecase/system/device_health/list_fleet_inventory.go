package devicehealth

import (
	"context"
	"strings"

	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type ListFleetInventoryUseCase struct {
	Repo portssystem.FleetInventoryRepository
}

func (uc ListFleetInventoryUseCase) Execute(ctx context.Context, f portssystem.FleetInventoryFilter) ([]portssystem.FleetInventoryItem, uint64, error) {
	if uc.Repo == nil || (f.DeviceType != "camera" && f.DeviceType != "dvr") || f.Limit == 0 || f.Limit > 100 {
		return nil, 0, ErrInvalidInput
	}
	switch f.Status {
	case "", "active", "inactive", "error", "offline":
	default:
		return nil, 0, ErrInvalidInput
	}
	switch f.LastAlertSeverity {
	case "", "low", "medium", "high", "critical":
	default:
		return nil, 0, ErrInvalidInput
	}
	switch f.LastAlertState {
	case "", "open", "acknowledged", "resolved":
	default:
		return nil, 0, ErrInvalidInput
	}
	if f.AfterID != 0 && (f.Offset != 0 || (f.AttentionOnly && f.AfterStatus != "error" && f.AfterStatus != "offline")) {
		return nil, 0, ErrInvalidInput
	}
	f.Query = strings.TrimSpace(f.Query)
	return uc.Repo.ListFleetInventory(ctx, f)
}
