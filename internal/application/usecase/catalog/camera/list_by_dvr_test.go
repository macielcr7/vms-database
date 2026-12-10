package camera

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

func TestListByDvrUseCase_Validate(t *testing.T) {
	uc := ListByDvrUseCase{Repo: fakeCameraRepo{}}
	_, err := uc.Execute(context.Background(), ListByDvrInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestListByDvrUseCase_Ok(t *testing.T) {
	uc := ListByDvrUseCase{Repo: fakeCameraRepoListByDvr{}}
	items, err := uc.Execute(context.Background(), ListByDvrInput{DvrID: 123})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(items) != 1 || items[0].DvrID != 123 {
		t.Fatalf("unexpected items=%v", items)
	}
}

type fakeCameraRepoListByDvr struct{}

func (fakeCameraRepoListByDvr) Get(context.Context, uint64) (domaincatalog.Camera, error) {
	return domaincatalog.Camera{}, nil
}
func (fakeCameraRepoListByDvr) ListByDvr(_ context.Context, dvrID uint64) ([]domaincatalog.Camera, error) {
	return []domaincatalog.Camera{{ID: 1, DvrID: dvrID}}, nil
}
func (fakeCameraRepoListByDvr) List(context.Context, portscatalog.CameraListFilter, portscommon.Pagination) ([]domaincatalog.Camera, uint64, error) {
	return nil, 0, nil
}
