package camera

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type fakeListRepo struct {
	items []domaincatalog.Camera
	total uint64
	err   error
}

func (r fakeListRepo) Get(ctx context.Context, cameraID uint64) (domaincatalog.Camera, error) {
	return domaincatalog.Camera{}, nil
}
func (r fakeListRepo) ListByDvr(ctx context.Context, dvrID uint64) ([]domaincatalog.Camera, error) { return nil, nil }
func (r fakeListRepo) List(ctx context.Context, filter portscatalog.CameraListFilter, p portscommon.Pagination) ([]domaincatalog.Camera, uint64, error) {
	return r.items, r.total, r.err
}

func TestListUseCase_Execute_requiresRepo(t *testing.T) {
	_, err := (ListUseCase{}).Execute(context.Background(), ListInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestListUseCase_Execute_normalizesNilItems(t *testing.T) {
	out, err := (ListUseCase{Repo: fakeListRepo{items: nil, total: 7}}).Execute(context.Background(), ListInput{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Items == nil {
		t.Fatalf("expected items slice")
	}
	if out.Total != 7 {
		t.Fatalf("total=%d want 7", out.Total)
	}
}
