package recording_schedule

import (
	"context"
	"fmt"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

// GetRecoveryUseCase reads the recovery report for a target.
type GetRecoveryUseCase struct{ Repo ports.RecoveryRepository }

func (u GetRecoveryUseCase) Execute(ctx context.Context, target ports.RecoveryTarget) (ports.RecoveryReport, error) {
	if err := validateRecoveryTarget(target); err != nil {
		return ports.RecoveryReport{}, err
	}
	return u.Repo.GetRecovery(ctx, target)
}

func validateRecoveryTarget(target ports.RecoveryTarget) error {
	switch target.Scope {
	case ports.RecoveryScopeGlobal:
		if target.TargetID == 0 {
			return nil
		}
	case ports.RecoveryScopeCondominium, ports.RecoveryScopeDVR, ports.RecoveryScopeCamera:
		if target.TargetID > 0 {
			return nil
		}
	}
	return fmt.Errorf("%w: invalid recovery scope or target ID", ErrInvalidInput)
}
