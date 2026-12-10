package dvr

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

func TestListActiveUseCase_RepoRequired(t *testing.T) {
	uc := ListActiveUseCase{}
	_, err := uc.Execute(context.Background())
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestListActiveUseCase_Ok(t *testing.T) {
	uc := ListActiveUseCase{Repo: fakeDvrRepoListActive{}}
	items, err := uc.Execute(context.Background())
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if len(items) != 0 {
		t.Fatalf("len=%d, want 0", len(items))
	}
}

type fakeDvrRepoListActive struct{}

func (fakeDvrRepoListActive) ListActive(context.Context) ([]domaincatalog.Dvr, error) {
	return nil, nil
}
func (fakeDvrRepoListActive) Get(context.Context, uint64) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (fakeDvrRepoListActive) List(context.Context, portscatalog.DvrListFilter, portscommon.Pagination) ([]domaincatalog.Dvr, uint64, error) {
	return nil, 0, nil
}
