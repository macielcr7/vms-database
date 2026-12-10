package dvr

import (
	"context"
	"testing"

	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type fakeCountRepo struct {
	total  uint64
	filter portscatalog.DvrListFilter
}

func (r *fakeCountRepo) Count(_ context.Context, filter portscatalog.DvrListFilter) (uint64, error) {
	r.filter = filter
	return r.total, nil
}

func TestCountUseCase_Execute_rejectsUnsupportedManufacturer(t *testing.T) {
	_, err := (CountUseCase{Repo: &fakeCountRepo{}}).Execute(context.Background(), CountInput{
		Filter: portscatalog.DvrListFilter{Manufacturer: "generic"},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestCountUseCase_Execute_normalizesIntelbrasToDahua(t *testing.T) {
	repo := &fakeCountRepo{total: 2}

	total, err := (CountUseCase{Repo: repo}).Execute(context.Background(), CountInput{
		Filter: portscatalog.DvrListFilter{Manufacturer: "Intelbras"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 2 {
		t.Fatalf("total=%d want 2", total)
	}
	if repo.filter.Manufacturer != "dahua" {
		t.Fatalf("manufacturer=%q want %q", repo.filter.Manufacturer, "dahua")
	}
}
