package replay

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type fakeReplayRepo struct{}

func (fakeReplayRepo) Create(ctx context.Context, p portsmedia.ReplaySessionCreateParams) (domainmedia.ReplaySession, error) {
	return domainmedia.ReplaySession{}, nil
}
func (fakeReplayRepo) List(context.Context, portsmedia.ReplaySessionListFilter, portscommon.Pagination) ([]domainmedia.ReplaySession, uint64, error) {
	return nil, 0, nil
}
func (fakeReplayRepo) Get(ctx context.Context, replayID uint64) (domainmedia.ReplaySession, error) {
	return domainmedia.ReplaySession{}, nil
}
func (fakeReplayRepo) Update(ctx context.Context, replayID uint64, patch portsmedia.ReplaySessionUpdatePatch) (bool, error) {
	return true, nil
}
func (fakeReplayRepo) ReserveRecovery(context.Context, uint64, uint64) (domainmedia.ReplaySession, bool, error) {
	return domainmedia.ReplaySession{}, false, nil
}
func (fakeReplayRepo) UpdateCapture(context.Context, uint64, portsmedia.ReplayCaptureUpdate) (portsmedia.ReplayCaptureResult, error) {
	return portsmedia.ReplayCaptureResult{}, nil
}
func (fakeReplayRepo) ListPendingConversion(context.Context, []string, uint32) ([]domainmedia.ReplaySession, error) {
	return nil, nil
}
func (fakeReplayRepo) ListExpired(context.Context, time.Time, []string, []string, uint32) ([]domainmedia.ReplaySession, error) {
	return nil, nil
}
func (fakeReplayRepo) Delete(context.Context, uint64) (bool, error) {
	return true, nil
}
