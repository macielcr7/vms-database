package replay

import (
	"context"
	"errors"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type fakeGetReplayRepo struct {
	fakeReplayRepo
	item  domainmedia.ReplaySession
	err   error
	gotID uint64
}

func (f *fakeGetReplayRepo) Create(context.Context, portsmedia.ReplaySessionCreateParams) (domainmedia.ReplaySession, error) {
	return domainmedia.ReplaySession{}, nil
}

func (f *fakeGetReplayRepo) List(context.Context, portsmedia.ReplaySessionListFilter, portscommon.Pagination) ([]domainmedia.ReplaySession, uint64, error) {
	return nil, 0, nil
}

func (f *fakeGetReplayRepo) Get(_ context.Context, replayID uint64) (domainmedia.ReplaySession, error) {
	f.gotID = replayID
	return f.item, f.err
}

func (f *fakeGetReplayRepo) Update(context.Context, uint64, portsmedia.ReplaySessionUpdatePatch) (bool, error) {
	return true, nil
}
func (f *fakeGetReplayRepo) ListPendingConversion(context.Context, []string, uint32) ([]domainmedia.ReplaySession, error) {
	return nil, nil
}
func (f *fakeGetReplayRepo) ListExpired(context.Context, time.Time, []string, []string, uint32) ([]domainmedia.ReplaySession, error) {
	return nil, nil
}
func (f *fakeGetReplayRepo) Delete(context.Context, uint64) (bool, error) {
	return true, nil
}

func TestGetUseCase_RepoRequired(t *testing.T) {
	uc := GetUseCase{}
	_, err := uc.Execute(context.Background(), GetInput{ReplaySessionID: 1})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetUseCase_IDRequired(t *testing.T) {
	uc := GetUseCase{Repo: &fakeReplayRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetUseCase_Ok(t *testing.T) {
	repo := &fakeGetReplayRepo{item: domainmedia.ReplaySession{ID: 99, FilePath: "replays/x.dav"}}
	uc := GetUseCase{Repo: repo}

	item, err := uc.Execute(context.Background(), GetInput{ReplaySessionID: 99})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if item.ID != 99 {
		t.Fatalf("item.ID=%d want=99", item.ID)
	}
	if repo.gotID != 99 {
		t.Fatalf("gotID=%d want=99", repo.gotID)
	}
}

func TestGetUseCase_NotFoundBubblesUp(t *testing.T) {
	repo := &fakeGetReplayRepo{err: portscommon.ErrNotFound}
	uc := GetUseCase{Repo: repo}

	_, err := uc.Execute(context.Background(), GetInput{ReplaySessionID: 5})
	if !errors.Is(err, portscommon.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
