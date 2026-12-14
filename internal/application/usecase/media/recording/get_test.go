package recording

import (
	"context"
	"errors"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type fakeGetRecordingRepo struct {
	fakeRecordingRepo
	item  domainmedia.Recording
	err   error
	gotID uint64
}

func (f *fakeGetRecordingRepo) Create(context.Context, portsmedia.RecordingCreateParams) (domainmedia.Recording, error) {
	return domainmedia.Recording{}, nil
}

func (f *fakeGetRecordingRepo) List(context.Context, portsmedia.RecordingListFilter, portscommon.Pagination) ([]domainmedia.Recording, uint64, error) {
	return nil, 0, nil
}

func (f *fakeGetRecordingRepo) Get(_ context.Context, recordingID uint64) (domainmedia.Recording, error) {
	f.gotID = recordingID
	return f.item, f.err
}

func (f *fakeGetRecordingRepo) Update(context.Context, uint64, portsmedia.RecordingUpdatePatch) (bool, error) {
	return true, nil
}
func (f *fakeGetRecordingRepo) ListPendingConversion(context.Context, []string, uint32) ([]domainmedia.Recording, error) {
	return nil, nil
}
func (f *fakeGetRecordingRepo) ListExpired(context.Context, time.Time, uint32, []string, []string, uint32) ([]domainmedia.Recording, error) {
	return nil, nil
}
func (f *fakeGetRecordingRepo) Delete(context.Context, uint64) (bool, error) {
	return true, nil
}

func TestGetUseCase_RepoRequired(t *testing.T) {
	uc := GetUseCase{}
	_, err := uc.Execute(context.Background(), GetInput{RecordingID: 1})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetUseCase_IDRequired(t *testing.T) {
	uc := GetUseCase{Repo: &fakeRecordingRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetUseCase_Ok(t *testing.T) {
	repo := &fakeGetRecordingRepo{item: domainmedia.Recording{ID: 77, FilePath: "recordings/x.dav"}}
	uc := GetUseCase{Repo: repo}

	item, err := uc.Execute(context.Background(), GetInput{RecordingID: 77})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if item.ID != 77 {
		t.Fatalf("item.ID=%d want=77", item.ID)
	}
	if repo.gotID != 77 {
		t.Fatalf("gotID=%d want=77", repo.gotID)
	}
}

func TestGetUseCase_NotFoundBubblesUp(t *testing.T) {
	repo := &fakeGetRecordingRepo{err: portscommon.ErrNotFound}
	uc := GetUseCase{Repo: repo}

	_, err := uc.Execute(context.Background(), GetInput{RecordingID: 5})
	if !errors.Is(err, portscommon.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
