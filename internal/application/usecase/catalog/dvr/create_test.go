package dvr

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type fakeCreateRepo struct {
	in  portscatalog.DvrCreateParams
	out domaincatalog.Dvr
	err error
}

func (r *fakeCreateRepo) Create(ctx context.Context, p portscatalog.DvrCreateParams) (domaincatalog.Dvr, error) {
	r.in = p
	return r.out, r.err
}
func (r *fakeCreateRepo) Update(ctx context.Context, dvrID uint64, patch portscatalog.DvrUpdatePatch) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (r *fakeCreateRepo) Delete(ctx context.Context, dvrID uint64) (bool, error) { return false, nil }

func TestCreateUseCase_Execute_validatesInput(t *testing.T) {
	repo := &fakeCreateRepo{}
	_, err := (CreateUseCase{Repo: repo}).Execute(context.Background(), CreateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestCreateUseCase_Execute_defaultsStatus(t *testing.T) {
	repo := &fakeCreateRepo{}
	_, err := (CreateUseCase{Repo: repo}).Execute(context.Background(), CreateInput{
		Name:         "n",
		IPAddress:    "127.0.0.1",
		Manufacturer: "Intelbras",
		Username:     "u",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.in.Manufacturer != domaincatalog.DvrManufacturerDahua {
		t.Fatalf("manufacturer=%q want %q", repo.in.Manufacturer, domaincatalog.DvrManufacturerDahua)
	}
	if repo.in.Status != "active" {
		t.Fatalf("status=%q want %q", repo.in.Status, "active")
	}
}
