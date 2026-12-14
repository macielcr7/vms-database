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
	UserID       uint64
	Action       string
	CreatedSince time.Time
}

// UserActivityLogCursor orders activity logs with the same creation timestamp by ID.
type UserActivityLogCursor struct {
	CreatedAt time.Time
	LogID     uint64
}

type ActivityLogRepository interface {
	CreateUserActivityLog(ctx context.Context, p UserActivityLogCreateParams) (uint64, error)
	ListUserActivityLogs(ctx context.Context, filter UserActivityLogListFilter, p portscommon.Pagination) ([]UserActivityLog, uint64, error)
	ListUserActivityLogsPage(ctx context.Context, filter UserActivityLogListFilter, before *UserActivityLogCursor, limit int) ([]UserActivityLog, error)
}
