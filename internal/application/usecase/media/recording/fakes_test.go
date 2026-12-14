package recording

import (
	"context"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type fakeRecordingRepo struct{}

func (fakeRecordingRepo) Create(ctx context.Context, p portsmedia.RecordingCreateParams) (domainmedia.Recording, error) {
	return domainmedia.Recording{}, nil
}
func (fakeRecordingRepo) Get(ctx context.Context, recordingID uint64) (domainmedia.Recording, error) {
	return domainmedia.Recording{}, nil
}
func (fakeRecordingRepo) List(context.Context, portsmedia.RecordingListFilter, portscommon.Pagination) ([]domainmedia.Recording, uint64, error) {
	return nil, 0, nil
}
func (fakeRecordingRepo) Update(ctx context.Context, recordingID uint64, patch portsmedia.RecordingUpdatePatch) (bool, error) {
	return true, nil
}
func (fakeRecordingRepo) ReserveContinuation(context.Context, uint64, uint32) (portsmedia.RecordingContinuation, error) {
	return portsmedia.RecordingContinuation{}, nil
}
func (fakeRecordingRepo) UpdateContinuation(context.Context, uint64, portsmedia.RecordingContinuationUpdate) (portsmedia.RecordingContinuationResult, error) {
	return portsmedia.RecordingContinuationResult{}, nil
}
func (fakeRecordingRepo) ListPendingConversion(context.Context, []string, uint32) ([]domainmedia.Recording, error) {
	return nil, nil
}
func (fakeRecordingRepo) ListExpired(context.Context, time.Time, uint32, []string, []string, uint32) ([]domainmedia.Recording, error) {
	return nil, nil
}
func (fakeRecordingRepo) Delete(context.Context, uint64) (bool, error) {
	return true, nil
}
