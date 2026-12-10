package dvr

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type fakeListRepo struct {
	items []domaincatalog.Dvr
	total uint64
	err   error
}

func (r fakeListRepo) ListActive(ctx context.Context) ([]domaincatalog.Dvr, error) { return nil, nil }
func (r fakeListRepo) Get(ctx context.Context, dvrID uint64) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (r fakeListRepo) List(ctx context.Context, filter portscatalog.DvrListFilter, p portscommon.Pagination) ([]domaincatalog.Dvr, uint64, error) {
	return r.items, r.total, r.err
}

func TestListUseCase_Execute_requiresRepo(t *testing.T) {
	_, err := (ListUseCase{}).Execute(context.Background(), ListInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestListUseCase_Execute_normalizesNilItems(t *testing.T) {
	out, err := (ListUseCase{Repo: fakeListRepo{items: nil, total: 3}}).Execute(context.Background(), ListInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Items == nil {
		t.Fatalf("expected items slice")
	}
	if out.Total != 3 {
		t.Fatalf("total=%d want 3", out.Total)
	}
}

func TestListUseCase_Execute_rejectsUnsupportedManufacturer(t *testing.T) {
	_, err := (ListUseCase{Repo: fakeListRepo{}}).Execute(context.Background(), ListInput{
		Filter: portscatalog.DvrListFilter{Manufacturer: "generic"},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
}
