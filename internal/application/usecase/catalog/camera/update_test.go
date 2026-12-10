package camera

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type fakeUpdateRepo struct {
	id    uint64
	patch portscatalog.CameraUpdatePatch
	out   domaincatalog.Camera
	err   error
}

func (r *fakeUpdateRepo) Create(ctx context.Context, p portscatalog.CameraCreateParams) (domaincatalog.Camera, error) {
	return domaincatalog.Camera{}, nil
}
func (r *fakeUpdateRepo) Update(ctx context.Context, cameraID uint64, patch portscatalog.CameraUpdatePatch) (domaincatalog.Camera, error) {
	r.id = cameraID
	r.patch = patch
	return r.out, r.err
}
func (r *fakeUpdateRepo) Delete(ctx context.Context, cameraID uint64) (bool, error) { return false, nil }

func TestUpdateUseCase_Execute_requiresId(t *testing.T) {
	_, err := (UpdateUseCase{Repo: &fakeUpdateRepo{}}).Execute(context.Background(), UpdateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestUpdateUseCase_Execute_callsRepo(t *testing.T) {
	repo := &fakeUpdateRepo{}
	_, err := (UpdateUseCase{Repo: repo}).Execute(context.Background(), UpdateInput{CameraID: 11})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.id != 11 {
		t.Fatalf("id=%d want 11", repo.id)
	}
	if repo.patch != (portscatalog.CameraUpdatePatch{}) {
		t.Fatalf("expected empty patch")
	}
}
