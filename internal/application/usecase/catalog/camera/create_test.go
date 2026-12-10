package camera

import (
	"context"
	"testing"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

type fakeCreateRepo struct {
	in  portscatalog.CameraCreateParams
	out domaincatalog.Camera
	err error
}

func (r *fakeCreateRepo) Create(ctx context.Context, p portscatalog.CameraCreateParams) (domaincatalog.Camera, error) {
	r.in = p
	return r.out, r.err
}
func (r *fakeCreateRepo) Update(ctx context.Context, cameraID uint64, patch portscatalog.CameraUpdatePatch) (domaincatalog.Camera, error) {
	return domaincatalog.Camera{}, nil
}
func (r *fakeCreateRepo) Delete(ctx context.Context, cameraID uint64) (bool, error) {
	return false, nil
}

func TestCreateUseCase_Execute_validatesInput(t *testing.T) {
	repo := &fakeCreateRepo{}
	_, err := (CreateUseCase{Repo: repo}).Execute(context.Background(), CreateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestCreateUseCase_Execute_defaults(t *testing.T) {
	repo := &fakeCreateRepo{}
	_, err := (CreateUseCase{Repo: repo}).Execute(context.Background(), CreateInput{
		DvrID: 1,
		Name:  "cam",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.in.StreamType != "main" {
		t.Fatalf("stream_type=%q want %q", repo.in.StreamType, "main")
	}
	if repo.in.Status != "active" {
		t.Fatalf("status=%q want %q", repo.in.Status, "active")
	}
}
