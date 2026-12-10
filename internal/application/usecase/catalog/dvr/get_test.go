package dvr

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

func TestGetUseCase_Validate(t *testing.T) {
	uc := GetUseCase{Repo: fakeDvrRepo{}}
	_, err := uc.Execute(context.Background(), GetInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestGetUseCase_Ok(t *testing.T) {
	uc := GetUseCase{Repo: fakeDvrRepo{}}
	got, err := uc.Execute(context.Background(), GetInput{DvrID: 123})
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if got.ID != 123 {
		t.Fatalf("id=%d, want %d", got.ID, 123)
	}
}

type fakeDvrRepo struct{}

func (fakeDvrRepo) ListActive(context.Context) ([]domaincatalog.Dvr, error) { return nil, nil }
func (fakeDvrRepo) Get(_ context.Context, dvrID uint64) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{ID: dvrID}, nil
}
func (fakeDvrRepo) List(context.Context, portscatalog.DvrListFilter, portscommon.Pagination) ([]domaincatalog.Dvr, uint64, error) {
	return nil, 0, nil
}
func (fakeDvrRepo) Create(context.Context, portscatalog.DvrCreateParams) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (fakeDvrRepo) Update(context.Context, uint64, portscatalog.DvrUpdatePatch) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (fakeDvrRepo) Delete(context.Context, uint64) (bool, error) { return false, nil }
