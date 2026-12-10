package camera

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

func (r *fakeDeleteRepo) Create(ctx context.Context, p portscatalog.CameraCreateParams) (domaincatalog.Camera, error) {
	return domaincatalog.Camera{}, nil
}
func (r *fakeDeleteRepo) Update(ctx context.Context, cameraID uint64, patch portscatalog.CameraUpdatePatch) (domaincatalog.Camera, error) {
	return domaincatalog.Camera{}, nil
}
func (r *fakeDeleteRepo) Delete(ctx context.Context, cameraID uint64) (bool, error) {
	r.id = cameraID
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
	out, err := (DeleteUseCase{Repo: repo}).Execute(context.Background(), DeleteInput{CameraID: 8})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !out {
		t.Fatalf("expected true")
	}
	if repo.id != 8 {
		t.Fatalf("id=%d want 8", repo.id)
	}
}
