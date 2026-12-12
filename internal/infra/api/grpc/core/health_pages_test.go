package core

import (
	"context"
	"strings"
	"testing"

	catalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type dvrPageStub struct {
	portscatalog.DvrReadRepository
	got  portscatalog.HealthPage
	rows []catalog.Dvr
}

func (s *dvrPageStub) ListActiveHealthPage(_ context.Context, p portscatalog.HealthPage) ([]catalog.Dvr, error) {
	s.got = p
	var out []catalog.Dvr
	for _, d := range s.rows {
		if d.ID > p.AfterID {
			out = append(out, d)
			if len(out) == p.Limit {
				break
			}
		}
	}
	return out, nil
}

type cameraPageStub struct {
	portscatalog.CameraReadRepository
	got  portscatalog.HealthPage
	ids  []uint64
	rows []catalog.Camera
}

func (s *cameraPageStub) ListHealthPage(_ context.Context, ids []uint64, p portscatalog.HealthPage) ([]catalog.Camera, error) {
	s.got = p
	s.ids = ids
	var out []catalog.Camera
	for _, c := range s.rows {
		if c.ID > p.AfterID {
			out = append(out, c)
			if len(out) == p.Limit {
				break
			}
		}
	}
	return out, nil
}

func TestDvrHealthPagesRespectWireBytesCursorAndScope(t *testing.T) {
	repo := &dvrPageStub{rows: []catalog.Dvr{{ID: 1, Name: strings.Repeat("a", 70), Status: "active"}, {ID: 2, Name: strings.Repeat("b", 70), Status: "active"}, {ID: 3, Name: strings.Repeat("c", 70), Status: "active"}}}
	h := NewCoreHandler(repo, nil)
	req := &corepb.ListDvrHealthPageRequest{PageSize: 100, MaxBytes: 120, Context: &commonpb.RequestContext{CondominiumId: 9}}
	var ids []uint64
	for {
		page, err := h.ListDvrHealthPage(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if proto.Size(page) > int(req.MaxBytes) || len(page.Dvrs) != 1 {
			t.Fatalf("wire bytes=%d page=%+v", proto.Size(page), page)
		}
		ids = append(ids, page.Dvrs[0].Id)
		if repo.got.CondominiumID != 9 || repo.got.Limit != 101 {
			t.Fatalf("query=%+v", repo.got)
		}
		if !page.HasMore {
			break
		}
		req.AfterId = page.NextAfterId
	}
	if len(ids) != 3 || ids[0] != 1 || ids[1] != 2 || ids[2] != 3 {
		t.Fatalf("ids=%v", ids)
	}
}
func TestCameraHealthPageGroupsIdsAndRejectsInvalidRequests(t *testing.T) {
	repo := &cameraPageStub{rows: []catalog.Camera{{ID: 3, DvrID: 1, Name: "a", Status: "active"}, {ID: 9, DvrID: 2, Name: "b", Status: "inactive"}, {ID: 11, DvrID: 1, Name: "c", Status: "error"}}}
	h := NewCoreHandler(nil, repo)
	req := &corepb.ListCameraHealthPageRequest{DvrIds: []uint64{1, 2}, PageSize: 2, MaxBytes: 1024}
	page, err := h.ListCameraHealthPage(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Cameras) != 2 || !page.HasMore || page.NextAfterId != 9 || len(repo.ids) != 2 || repo.got.Limit != 3 {
		t.Fatalf("page=%+v query=%+v", page, repo.got)
	}
	req.AfterId = page.NextAfterId
	page, err = h.ListCameraHealthPage(context.Background(), req)
	if err != nil || len(page.GetCameras()) != 1 || page.Cameras[0].Id != 11 || page.HasMore {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	req.DvrIds = []uint64{1, 1}
	if _, err = h.ListCameraHealthPage(context.Background(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("duplicate code=%v", status.Code(err))
	}
	if _, err = h.ListDvrHealthPage(context.Background(), &corepb.ListDvrHealthPageRequest{PageSize: 101, MaxBytes: 1024}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("limit code=%v", status.Code(err))
	}
	if _, err = h.ListDvrHealthPage(context.Background(), &corepb.ListDvrHealthPageRequest{PageSize: 0, MaxBytes: 1024}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("zero size code=%v", status.Code(err))
	}
}
