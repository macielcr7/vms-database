package system

import (
	"context"
	"strings"
	"testing"

	usecase "github.com/macielcr7/vms-database/internal/application/usecase/system/storage_incident"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	"github.com/macielcr7/vms-database/internal/infra/api/grpc/admission"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type storageIncidentListFixture struct {
	portssystem.StorageIncidentRepository
	list portssystem.StorageIncidentList
}

func (f *storageIncidentListFixture) ListStorageIncidents(_ context.Context, in portssystem.StorageIncidentList) ([]domainsystem.StorageIncident, bool, error) {
	f.list = in
	return []domainsystem.StorageIncident{{ID: 1, Members: []domainsystem.StorageIncidentMember{{
		Channel: 1, CameraName: strings.Repeat("a", admission.MaxMessageBytes),
	}}}}, false, nil
}

func TestStorageIncidentListRejectsOversizeWithoutTruncating(t *testing.T) {
	repo := &storageIncidentListFixture{}
	h := &SystemHandler{ucStorageIncidents: usecase.UseCase{Repo: repo}}
	request := &systempb.ListStorageIncidentsRequest{
		Context: &commonpb.RequestContext{SourceService: "vms-gateway", UserId: 7, CondominiumId: 8, RoleId: 4},
	}
	response, err := h.ListStorageIncidents(t.Context(), request)
	if status.Code(err) != codes.ResourceExhausted || response != nil {
		t.Fatalf("oversized page should fail explicitly, got response=%v err=%v", response, err)
	}
	if repo.list.Scope.ActorID != 7 || repo.list.Scope.CondominiumID != 8 || repo.list.Limit != 10 {
		t.Fatalf("unexpected repository query: %#v", repo.list)
	}
	request.Limit = 21
	if _, err := h.ListStorageIncidents(t.Context(), request); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("excessive page size: %v", err)
	}
	request.Limit, request.Context.CondominiumId = 10, 0
	if _, err := h.ListStorageIncidents(t.Context(), request); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("syndic request without a condominium: %v", err)
	}
}
