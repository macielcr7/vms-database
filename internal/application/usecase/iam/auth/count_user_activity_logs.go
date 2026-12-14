package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type activityLogCountRepository interface {
	CountUserActivityLogs(ctx context.Context, filter portsiam.UserActivityLogListFilter) (uint64, error)
}

type CountUserActivityLogsInput struct {
	UserID       uint64
	Action       string
	CreatedSince time.Time
}

type CountUserActivityLogsUseCase struct {
	Repo activityLogCountRepository
}

func (uc CountUserActivityLogsUseCase) Execute(ctx context.Context, in CountUserActivityLogsInput) (uint64, error) {
	if uc.Repo == nil {
		return 0, fmt.Errorf("%w: activity log repo is required", ErrInvalidInput)
	}

	return uc.Repo.CountUserActivityLogs(ctx, portsiam.UserActivityLogListFilter{
		UserID:       in.UserID,
		Action:       strings.TrimSpace(in.Action),
		CreatedSince: in.CreatedSince,
	})
}
