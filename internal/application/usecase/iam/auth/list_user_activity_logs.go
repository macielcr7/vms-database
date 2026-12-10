package auth

import (
	"context"
	"fmt"
	"strings"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type ListUserActivityLogsInput struct {
	UserID  uint64
	Action  string
	Page    uint32
	PerPage uint32
}

type ListUserActivityLogsUseCase struct {
	Repo portsiam.ActivityLogRepository
}

func (uc ListUserActivityLogsUseCase) Execute(ctx context.Context, in ListUserActivityLogsInput) ([]portsiam.UserActivityLog, uint64, error) {
	if uc.Repo == nil {
		return nil, 0, fmt.Errorf("%w: activity log repo is required", ErrInvalidInput)
	}

	p := portscommon.Pagination{
		Page:    int(in.Page),
		PerPage: int(in.PerPage),
	}
	if p.Page == 0 {
		p.Page = 1
	}
	if p.PerPage == 0 {
		p.PerPage = 50
	}
	if p.PerPage > 500 {
		return nil, 0, fmt.Errorf("%w: per_page must be less than or equal to 500", ErrInvalidInput)
	}

	return uc.Repo.ListUserActivityLogs(ctx, portsiam.UserActivityLogListFilter{
		UserID: in.UserID,
		Action: strings.TrimSpace(in.Action),
	}, p)
}
