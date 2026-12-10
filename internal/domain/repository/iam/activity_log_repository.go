package iam

import (
	"context"
	"time"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type UserActivityLogCreateParams struct {
	UserID       uint64
	Action       string
	ResourceType string
	ResourceID   uint64
	DetailsJSON  string
	IPAddress    string
	UserAgent    string
	SessionID    string
}

type UserActivityLog struct {
	ID           uint64
	UserID       uint64
	Action       string
	ResourceType string
	ResourceID   uint64
	DetailsJSON  string
	IPAddress    string
	UserAgent    string
	SessionID    string
	CreatedAt    time.Time
}

type UserActivityLogListFilter struct {
	UserID uint64
	Action string
}

type ActivityLogRepository interface {
	CreateUserActivityLog(ctx context.Context, p UserActivityLogCreateParams) (uint64, error)
	ListUserActivityLogs(ctx context.Context, filter UserActivityLogListFilter, p portscommon.Pagination) ([]UserActivityLog, uint64, error)
}
