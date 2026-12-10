package dvr

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type fakeDeleteRepo struct {
	id  uint64
	out bool
	err error
}

func (r *fakeDeleteRepo) Create(ctx context.Context, p portscatalog.DvrCreateParams) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (r *fakeDeleteRepo) Update(ctx context.Context, dvrID uint64, patch portscatalog.DvrUpdatePatch) (domaincatalog.Dvr, error) {
	return domaincatalog.Dvr{}, nil
}
func (r *fakeDeleteRepo) Delete(ctx context.Context, dvrID uint64) (bool, error) {
	r.id = dvrID
	return r.out, r.err
}

func TestDeleteUseCase_Execute_requiresId(t *testing.T) {
	_, err := (DeleteUseCase{Repo: &fakeDeleteRepo{}}).Execute(context.Background(), DeleteInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestDeleteUseCase_Execute_callsRepo(t *testing.T) {
	repo := &fakeDeleteRepo{out: true}
	out, err := (DeleteUseCase{Repo: repo}).Execute(context.Background(), DeleteInput{DvrID: 9})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !out {
		t.Fatalf("expected true")
	}
	if repo.id != 9 {
		t.Fatalf("id=%d want 9", repo.id)
	}
}
