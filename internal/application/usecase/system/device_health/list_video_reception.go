package devicehealth

import (
	"context"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

// ListReceptionUseCase limits historical reads to the operator's time presets.
type ListReceptionUseCase struct{ Repo ports.ReceptionReader }

func (uc ListReceptionUseCase) Execute(ctx context.Context, cameraID, scope uint64, days uint32) (domain.ReceptionHistory, error) {
	if uc.Repo == nil {
		return domain.ReceptionHistory{}, ErrReceptionUnavailable
	}
	if cameraID == 0 || (days != 1 && days != 7 && days != 30) {
		return domain.ReceptionHistory{}, ErrInvalidInput
	}
	return uc.Repo.ListVideoReception(ctx, cameraID, scope, days)
}
