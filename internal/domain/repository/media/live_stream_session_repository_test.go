package media

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type liveStreamSessionRepositoryStub struct{}

func (liveStreamSessionRepositoryStub) Create(context.Context, LiveStreamSessionCreateParams) (domainmedia.LiveStreamSession, error) {
	return domainmedia.LiveStreamSession{ID: 1, CameraID: 9}, nil
}

func (liveStreamSessionRepositoryStub) List(context.Context, LiveStreamSessionListFilter, portscommon.Pagination, time.Time) ([]domainmedia.LiveStreamSession, uint64, error) {
	return []domainmedia.LiveStreamSession{{ID: 1, CameraID: 9}}, 1, nil
}

func (liveStreamSessionRepositoryStub) Get(context.Context, uint64) (domainmedia.LiveStreamSession, error) {
	return domainmedia.LiveStreamSession{ID: 1, CameraID: 9}, nil
}

func (liveStreamSessionRepositoryStub) Renew(context.Context, uint64, LiveStreamSessionRenewParams, time.Time) (domainmedia.LiveStreamSession, error) {
	return domainmedia.LiveStreamSession{ID: 1, StreamID: "stream-1"}, nil
}

func (liveStreamSessionRepositoryStub) UpdateStreamState(context.Context, uint64, LiveStreamSessionStreamStateParams, time.Time) (domainmedia.LiveStreamSession, error) {
	return domainmedia.LiveStreamSession{ID: 1, RequestedStreamType: "main", EffectiveStreamType: "sub"}, nil
}

func (liveStreamSessionRepositoryStub) Delete(context.Context, uint64) (DeleteLiveStreamSessionOutput, error) {
	return DeleteLiveStreamSessionOutput{
		Deleted: true,
		Session: domainmedia.LiveStreamSession{ID: 1},
	}, nil
}

func (liveStreamSessionRepositoryStub) CountActiveByCamera(context.Context, uint64, time.Time) (uint32, error) {
	return 2, nil
}

func (liveStreamSessionRepositoryStub) ListExpired(context.Context, time.Time, uint32) ([]domainmedia.LiveStreamSession, error) {
	return []domainmedia.LiveStreamSession{{ID: 1}}, nil
}

func TestLiveStreamSessionRepositoryInterfaceContract(t *testing.T) {
	t.Parallel()

	var repo LiveStreamSessionRepository = liveStreamSessionRepositoryStub{}

	session, err := repo.Create(context.Background(), LiveStreamSessionCreateParams{CameraID: 9})
	if err != nil {
		t.Fatalf("Create error: %v", err)
	}
	if session.ID != 1 {
		t.Fatalf("session=%+v", session)
	}
}

var _ LiveStreamSessionRepository = liveStreamSessionRepositoryStub{}
