package auth

import (
	"context"
	"fmt"
	"strings"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

const activityLogPageSize = 100

// ListUserActivityLogsPageUseCase reads one activity log page without a count.
type ListUserActivityLogsPageUseCase struct {
	Repo portsiam.ActivityLogRepository
}

// Execute reads logs older than before in descending timestamp and ID order.
func (uc ListUserActivityLogsPageUseCase) Execute(ctx context.Context, filter portsiam.UserActivityLogListFilter, before *portsiam.UserActivityLogCursor) ([]portsiam.UserActivityLog, *portsiam.UserActivityLogCursor, error) {
	if uc.Repo == nil {
		return nil, nil, fmt.Errorf("%w: activity log repo is required", ErrInvalidInput)
	}
	if before != nil && before.LogID == 0 {
		return nil, nil, fmt.Errorf("%w: cursor log_id is required", ErrInvalidInput)
	}
	filter.Action = strings.TrimSpace(filter.Action)
	items, err := uc.Repo.ListUserActivityLogsPage(ctx, filter, before, activityLogPageSize+1)
	if err != nil {
		return nil, nil, err
	}
	if len(items) <= activityLogPageSize {
		return items, nil, nil
	}
	last := items[activityLogPageSize-1]
	return items[:activityLogPageSize], &portsiam.UserActivityLogCursor{CreatedAt: last.CreatedAt, LogID: last.ID}, nil
}
