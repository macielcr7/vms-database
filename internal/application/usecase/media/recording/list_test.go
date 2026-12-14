package recording

import (
	"context"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type listRecordingRepoSpy struct {
	fakeRecordingRepo
	filter portsmedia.RecordingListFilter
	p      portscommon.Pagination
	items  []domainmedia.Recording
	total  uint64
	err    error
}

func (s *listRecordingRepoSpy) Create(context.Context, portsmedia.RecordingCreateParams) (domainmedia.Recording, error) {
	panic("unexpected call to Create")
}

func (s *listRecordingRepoSpy) List(_ context.Context, filter portsmedia.RecordingListFilter, p portscommon.Pagination) ([]domainmedia.Recording, uint64, error) {
	s.filter = filter
	s.p = p
	return s.items, s.total, s.err
}

func (s *listRecordingRepoSpy) Get(context.Context, uint64) (domainmedia.Recording, error) {
	panic("unexpected call to Get")
}

func (s *listRecordingRepoSpy) Update(context.Context, uint64, portsmedia.RecordingUpdatePatch) (bool, error) {
	panic("unexpected call to Update")
}

func (s *listRecordingRepoSpy) ListPendingConversion(context.Context, []string, uint32) ([]domainmedia.Recording, error) {
	panic("unexpected call to ListPendingConversion")
}

func (s *listRecordingRepoSpy) ListExpired(context.Context, time.Time, uint32, []string, []string, uint32) ([]domainmedia.Recording, error) {
	panic("unexpected call to ListExpired")
}

func (s *listRecordingRepoSpy) Delete(context.Context, uint64) (bool, error) {
	panic("unexpected call to Delete")
}

func TestListUseCase_RequiresRepo(t *testing.T) {
	_, err := (ListUseCase{}).Execute(context.Background(), ListInput{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestListUseCase_DelegatesToRepository(t *testing.T) {
	repo := &listRecordingRepoSpy{
		items: []domainmedia.Recording{{ID: 9}},
		total: 1,
	}

	out, err := (ListUseCase{Repo: repo}).Execute(context.Background(), ListInput{
		Filter: portsmedia.RecordingListFilter{CameraID: 7, Status: "completed"},
		Pagination: portscommon.Pagination{
			Page:    2,
			PerPage: 15,
			Sort:    "start_time",
			Order:   "desc",
			Query:   "recording_9",
		},
	})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if out.Total != 1 || len(out.Items) != 1 || out.Items[0].ID != 9 {
		t.Fatalf("out=%+v", out)
	}
	if repo.filter.CameraID != 7 || repo.filter.Status != "completed" {
		t.Fatalf("filter=%+v", repo.filter)
	}
	if repo.p.Page != 2 || repo.p.PerPage != 15 || repo.p.Sort != "start_time" || repo.p.Order != "desc" {
		t.Fatalf("pagination=%+v", repo.p)
	}
}

func TestListUseCase_NormalizesNilItems(t *testing.T) {
	repo := &listRecordingRepoSpy{items: nil, total: 3}
	out, err := (ListUseCase{Repo: repo}).Execute(context.Background(), ListInput{})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if out.Items == nil || len(out.Items) != 0 || out.Total != 3 {
		t.Fatalf("out=%+v", out)
	}
}
