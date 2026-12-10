package replay

import (
	"context"
	"errors"
	"testing"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type listReplayRepoSpy struct {
	fakeReplayRepo
	filter portsmedia.ReplaySessionListFilter
	p      portscommon.Pagination
	items  []domainmedia.ReplaySession
	total  uint64
	err    error
}

func (s *listReplayRepoSpy) List(_ context.Context, filter portsmedia.ReplaySessionListFilter, p portscommon.Pagination) ([]domainmedia.ReplaySession, uint64, error) {
	s.filter = filter
	s.p = p
	return s.items, s.total, s.err
}

func TestListUseCase_RequiresRepo(t *testing.T) {
	_, err := (ListUseCase{}).Execute(context.Background(), ListInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListUseCase_DelegatesToRepository(t *testing.T) {
	repo := &listReplayRepoSpy{
		items: []domainmedia.ReplaySession{{ID: 9}},
		total: 1,
	}

	out, err := (ListUseCase{Repo: repo}).Execute(context.Background(), ListInput{
		Filter: portsmedia.ReplaySessionListFilter{DvrID: 1, CameraID: 2, Status: "failed", Query: "replay"},
		Pagination: portscommon.Pagination{
			Page:    2,
			PerPage: 10,
			Sort:    "start_time",
			Order:   "desc",
			Query:   "replay",
		},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(out.Items) != 1 || out.Items[0].ID != 9 || out.Total != 1 {
		t.Fatalf("out=%+v", out)
	}
	if repo.filter.DvrID != 1 || repo.filter.CameraID != 2 || repo.filter.Status != "failed" {
		t.Fatalf("filter=%+v", repo.filter)
	}
	if repo.p.Page != 2 || repo.p.PerPage != 10 {
		t.Fatalf("pagination=%+v", repo.p)
	}
}
