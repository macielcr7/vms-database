package media

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type RecordingScheduleListFilter struct {
	Window        *TimeWindow
	CondominiumID uint64
	ScheduleID    uint64
	DvrID         uint64
	CameraID      uint64
	Status        string
	Enabled       *bool
	Query         string
}

type RecordingScheduleRepository interface {
	Create(ctx context.Context, p domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error)
	List(ctx context.Context, filter RecordingScheduleListFilter, p portscommon.Pagination) ([]domainmedia.RecordingSchedule, uint64, error)
	Update(ctx context.Context, scheduleID uint64, p domainmedia.RecordingScheduleParams) (domainmedia.RecordingSchedule, error)
	Delete(ctx context.Context, scheduleID uint64) (bool, error)
	ListDue(ctx context.Context, now time.Time, limit uint32) ([]domainmedia.RecordingSchedule, error)
	UpdateRun(ctx context.Context, scheduleID uint64, lastRun *time.Time, nextRun time.Time) (bool, error)
}
