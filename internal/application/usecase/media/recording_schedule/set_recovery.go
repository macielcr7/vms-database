package recording_schedule

import (
	"context"
	"fmt"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

// SetRecoveryUseCase validates and saves a recovery policy.
type SetRecoveryUseCase struct{ Repo ports.RecoveryRepository }

func (u SetRecoveryUseCase) Execute(ctx context.Context, update ports.RecoveryUpdate) (ports.RecoveryReport, error) {
	if err := validateRecoveryTarget(update.RecoveryTarget); err != nil {
		return ports.RecoveryReport{}, err
	}
	if update.Scope == ports.RecoveryScopeGlobal {
		return ports.RecoveryReport{}, fmt.Errorf("%w: global recovery settings are read-only", ErrInvalidInput)
	}
	if update.UserID == 0 {
		return ports.RecoveryReport{}, fmt.Errorf("%w: user ID is required", ErrInvalidInput)
	}
	switch update.Mode {
	case ports.RecoveryModeEnabled:
		if update.MaxSeconds < 1 || update.MaxSeconds > 3600 {
			return ports.RecoveryReport{}, fmt.Errorf("%w: max_seconds must be between 1 and 3600 for enabled recovery", ErrInvalidInput)
		}
	case ports.RecoveryModeInherit, ports.RecoveryModeDisabled:
		if update.MaxSeconds != 0 {
			return ports.RecoveryReport{}, fmt.Errorf("%w: max_seconds must be zero for %s mode", ErrInvalidInput, update.Mode)
		}
	default:
		return ports.RecoveryReport{}, fmt.Errorf("%w: invalid recovery mode", ErrInvalidInput)
	}
	return u.Repo.SetRecovery(ctx, update)
}
