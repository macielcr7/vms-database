package camera

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

func TestGetUseCase_Validate(t *testing.T) {
	uc := GetUseCase{Repo: fakeCameraRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestGetUseCase_Ok(t *testing.T) {
	uc := GetUseCase{Repo: fakeCameraRepo{}}
	got, err := uc.Execute(context.Background(), GetInput{CameraID: 7})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if got.ID != 7 {
		t.Fatalf("id=%d, want %d", got.ID, 7)
	}
}

type fakeCameraRepo struct{}

func (fakeCameraRepo) Get(_ context.Context, cameraID uint64) (domaincatalog.Camera, error) {
	return domaincatalog.Camera{ID: cameraID}, nil
}
func (fakeCameraRepo) ListByDvr(context.Context, uint64) ([]domaincatalog.Camera, error) { return nil, nil }
func (fakeCameraRepo) List(context.Context, portscatalog.CameraListFilter, portscommon.Pagination) ([]domaincatalog.Camera, uint64, error) {
	return nil, 0, nil
}
