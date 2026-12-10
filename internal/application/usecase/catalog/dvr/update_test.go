package dvr

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type fakeUpdateRepo struct {
	id    uint64
	patch portscatalog.DvrUpdatePatch
	out   domaincatalog.Dvr
	err   error
}

func (r *fakeUpdateRepo) Create(ctx context.Context, p portscatalog.DvrCreateParams) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (r *fakeUpdateRepo) Update(ctx context.Context, dvrID uint64, patch portscatalog.DvrUpdatePatch) (domaincatalog.Dvr, error) {
	r.id = dvrID
	r.patch = patch
	return r.out, r.err
}
func (r *fakeUpdateRepo) Delete(ctx context.Context, dvrID uint64) (bool, error) { return false, nil }

func TestUpdateUseCase_Execute_requiresId(t *testing.T) {
	_, err := (UpdateUseCase{Repo: &fakeUpdateRepo{}}).Execute(context.Background(), UpdateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestUpdateUseCase_Execute_callsRepo(t *testing.T) {
	repo := &fakeUpdateRepo{}
	_, err := (UpdateUseCase{Repo: repo}).Execute(context.Background(), UpdateInput{DvrID: 10})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.id != 10 {
		t.Fatalf("id=%d want 10", repo.id)
	}
}
