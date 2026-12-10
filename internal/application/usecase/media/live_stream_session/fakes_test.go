package live_stream_session

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type fakeRepo struct {
	createFn            func(context.Context, portsmedia.LiveStreamSessionCreateParams) (domainmedia.LiveStreamSession, error)
	listFn              func(context.Context, portsmedia.LiveStreamSessionListFilter, portscommon.Pagination, time.Time) ([]domainmedia.LiveStreamSession, uint64, error)
	getFn               func(context.Context, uint64) (domainmedia.LiveStreamSession, error)
	renewFn             func(context.Context, uint64, portsmedia.LiveStreamSessionRenewParams, time.Time) (domainmedia.LiveStreamSession, error)
	updateStreamStateFn func(context.Context, uint64, portsmedia.LiveStreamSessionStreamStateParams, time.Time) (domainmedia.LiveStreamSession, error)
	deleteFn            func(context.Context, uint64) (portsmedia.DeleteLiveStreamSessionOutput, error)
	countActiveByCamera func(context.Context, uint64, time.Time) (uint32, error)
	listExpiredFn       func(context.Context, time.Time, uint32) ([]domainmedia.LiveStreamSession, error)
}

func (f fakeRepo) Create(ctx context.Context, p portsmedia.LiveStreamSessionCreateParams) (domainmedia.LiveStreamSession, error) {
	if f.createFn != nil {
		return f.createFn(ctx, p)
	}
	return domainmedia.LiveStreamSession{}, nil
}

func (f fakeRepo) List(ctx context.Context, filter portsmedia.LiveStreamSessionListFilter, p portscommon.Pagination, now time.Time) ([]domainmedia.LiveStreamSession, uint64, error) {
	if f.listFn != nil {
		return f.listFn(ctx, filter, p, now)
	}
	return nil, 0, nil
}

func (f fakeRepo) Get(ctx context.Context, sessionID uint64) (domainmedia.LiveStreamSession, error) {
	if f.getFn != nil {
		return f.getFn(ctx, sessionID)
	}
	return domainmedia.LiveStreamSession{}, nil
}

func (f fakeRepo) Renew(ctx context.Context, sessionID uint64, p portsmedia.LiveStreamSessionRenewParams, now time.Time) (domainmedia.LiveStreamSession, error) {
	if f.renewFn != nil {
		return f.renewFn(ctx, sessionID, p, now)
	}
	return domainmedia.LiveStreamSession{}, nil
}

func (f fakeRepo) UpdateStreamState(ctx context.Context, sessionID uint64, p portsmedia.LiveStreamSessionStreamStateParams, now time.Time) (domainmedia.LiveStreamSession, error) {
	if f.updateStreamStateFn != nil {
		return f.updateStreamStateFn(ctx, sessionID, p, now)
	}
	return domainmedia.LiveStreamSession{}, nil
}

func (f fakeRepo) Delete(ctx context.Context, sessionID uint64) (portsmedia.DeleteLiveStreamSessionOutput, error) {
	if f.deleteFn != nil {
		return f.deleteFn(ctx, sessionID)
	}
	return portsmedia.DeleteLiveStreamSessionOutput{}, nil
}

func (f fakeRepo) CountActiveByCamera(ctx context.Context, cameraID uint64, now time.Time) (uint32, error) {
	if f.countActiveByCamera != nil {
		return f.countActiveByCamera(ctx, cameraID, now)
	}
	return 0, nil
}

func (f fakeRepo) ListExpired(ctx context.Context, now time.Time, limit uint32) ([]domainmedia.LiveStreamSession, error) {
	if f.listExpiredFn != nil {
		return f.listExpiredFn(ctx, now, limit)
	}
	return nil, nil
}

type fakeClock struct {
	now time.Time
}

func (f fakeClock) Now() time.Time {
	if f.now.IsZero() {
		return time.Now().UTC()
	}
	return f.now
}
