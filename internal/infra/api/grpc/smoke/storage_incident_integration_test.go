//go:build integration

package smoke_test

import (
	"fmt"
	"testing"
	"time"

	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMySQLStorageIncidentWorkflow(t *testing.T) {
	db := controlContentionFixture(t)
	ctx := t.Context()
	condo, dvr, camera := seedLiveScope(t, db)
	otherCondo, _, _ := seedLiveScope(t, db)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	newActor := func(condominium uint64) *commonpb.RequestContext {
		t.Helper()
		name := fmt.Sprintf("incident-fixture-%d", condominium)
		id := insertRPCFixture(t, db, `
INSERT INTO users (username, email, password_hash, full_name, role_id, condominium_id, status)
VALUES (?, ?, 'fixture', 'Incident operator', 4, ?, 'active')`, name, name+"@example.test", condominium)
		clearControlFixture(t, db, "DELETE FROM users WHERE id = ?", id)
		return &commonpb.RequestContext{SourceService: "vms-gateway", UserId: id, RoleId: 4, CondominiumId: condominium}
	}
	actor, otherActor := newActor(condo), newActor(otherCondo)
	id := insertRPCFixture(t, db, `INSERT INTO storage_incidents(dvr_id, condominium_id, opened_at) VALUES (?, ?, UTC_TIMESTAMP(6))`, dvr, condo)
	closedID := insertRPCFixture(t, db, `INSERT INTO storage_incidents(dvr_id, condominium_id, opened_at, recovered_at, closed_at)
VALUES (?, ?, UTC_TIMESTAMP(6), UTC_TIMESTAMP(6), UTC_TIMESTAMP(6))`, dvr, condo)
	clearControlFixture(t, db, "DELETE FROM storage_incidents WHERE id IN (?, ?)", id, closedID)
	clearControlFixture(t, db, "UPDATE dvrs SET condominium_id = ? WHERE id = ?", condo, dvr)
	exec(`INSERT INTO storage_incident_members(incident_id, alert_id, camera_id, channel, started_at)
VALUES (?, ?, 0, 0, UTC_TIMESTAMP(6)), (?, ?, ?, 1, UTC_TIMESTAMP(6))`, id, dvr+1000000000, id, camera+2000000000, camera)
	service := grpcsystem.NewSystemHandler(nil, mysqlalert.New(db), nil, nil, nil, nil, nil, nil)
	list := func(request *systempb.ListStorageIncidentsRequest) *systempb.ListStorageIncidentsResponse {
		t.Helper()
		out, err := service.ListStorageIncidents(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	update := func(request *systempb.UpdateStorageIncidentRequest, expected codes.Code) *systempb.StorageIncident {
		t.Helper()
		out, err := service.UpdateStorageIncident(ctx, request)
		if status.Code(err) != expected {
			t.Fatalf("action %q: got %v, want %v (err=%v)", request.GetAction(), status.Code(err), expected, err)
		}
		return out.GetItem()
	}
	page := list(&systempb.ListStorageIncidentsRequest{Context: actor, Limit: 1})
	if len(page.GetItems()) != 1 || page.GetHasMore() || page.GetItems()[0].GetId() != id {
		t.Fatalf("unexpected open queue: %v", page)
	}
	page = list(&systempb.ListStorageIncidentsRequest{Context: actor, Limit: 1, IncludeResolved: true})
	if len(page.GetItems()) != 1 || !page.GetHasMore() || page.GetItems()[0].GetId() != closedID {
		t.Fatalf("unexpected first full page: %v", page)
	}
	page = list(&systempb.ListStorageIncidentsRequest{Context: actor, Limit: 1, Offset: 1, IncludeResolved: true})
	if len(page.GetItems()) != 1 || page.GetHasMore() || len(page.GetItems()[0].GetMembers()) != 2 {
		t.Fatalf("unexpected second page: %v", page)
	}
	if member := page.GetItems()[0].GetMembers()[1]; member.GetCameraId() != camera || member.GetChannel() != 1 || member.GetStartedAt() == nil {
		t.Fatalf("incorrect camera details: %v", member)
	}
	request := &systempb.UpdateStorageIncidentRequest{Context: otherActor, IncidentId: id, Revision: 1, Action: "claim"}
	update(request, codes.NotFound)
	request.Context = &commonpb.RequestContext{
		SourceService: "vms-gateway", UserId: otherActor.GetUserId(), RoleId: 4, CondominiumId: condo,
	}
	update(request, codes.PermissionDenied)
	request.Context = actor
	request.Action = "close"
	update(request, codes.FailedPrecondition)
	request.Action = "claim"
	claimed := update(request, codes.OK)
	if claimed.GetOwnerId() != actor.GetUserId() || claimed.GetOwnerName() != "Incident operator" || claimed.GetRevision() != 2 ||
		claimed.GetEvents()[0].GetActorId() != actor.GetUserId() || claimed.GetEvents()[0].GetNotification() {
		t.Fatalf("unexpected claim: %v", claimed)
	}
	update(request, codes.Aborted)
	request.Revision, request.Action, request.Comment = 2, "comment", "  confirmed at site  "
	commented := update(request, codes.OK)
	if event := commented.GetEvents()[0]; event.GetAction() != "comment" || event.GetComment() != "confirmed at site" {
		t.Fatalf("unexpected comment: %v", event)
	}
	request.Revision, request.Action, request.Comment = 3, "deadline", ""
	request.DueAt = timestamppb.New(time.Now().Add(-time.Hour))
	update(request, codes.InvalidArgument)
	request.DueAt = timestamppb.New(time.Now().Add(time.Hour).Truncate(time.Microsecond))
	if item := update(request, codes.OK); !item.GetDueAt().AsTime().Equal(request.DueAt.AsTime()) {
		t.Fatalf("unexpected deadline: %v", item)
	}
	request.Revision, request.Action, request.DueAt = 4, "mute", nil
	request.MutedUntil = timestamppb.New(time.Now().Add(8 * 24 * time.Hour))
	update(request, codes.InvalidArgument)
	request.MutedUntil = timestamppb.New(time.Now().Add(time.Hour).Truncate(time.Microsecond))
	if item := update(request, codes.OK); !item.GetMutedUntil().AsTime().Equal(request.MutedUntil.AsTime()) {
		t.Fatalf("unexpected mute: %v", item)
	}
	request.Revision, request.Action, request.MutedUntil = 5, "unmute", nil
	if item := update(request, codes.OK); item.GetMutedUntil() != nil {
		t.Fatalf("unmute retained deadline: %v", item)
	}
	exec("UPDATE storage_incidents SET recovered_at = UTC_TIMESTAMP(6) WHERE id = ?", id)
	request.Revision, request.Action = 6, "close"
	if item := update(request, codes.OK); item.GetClosedAt() == nil || item.GetRecoveredAt() == nil {
		t.Fatalf("unexpected close: %v", item)
	}
	request.Revision, request.Action = 7, "reopen"
	if item := update(request, codes.OK); item.GetClosedAt() != nil || item.GetRecoveredAt() == nil {
		t.Fatalf("reopen lost recovery: %v", item)
	}
	for range 21 {
		exec(`INSERT INTO storage_incident_events (incident_id, action, created_at) VALUES (?, 'fixture', UTC_TIMESTAMP(6))`, id)
	}
	page = list(&systempb.ListStorageIncidentsRequest{Context: actor, IncidentId: id})
	if events := page.GetItems()[0].GetEvents(); len(events) != 20 || events[0].GetId() <= events[19].GetId() {
		t.Fatalf("unexpected recent events: %v", events)
	}
	exec("UPDATE dvrs SET condominium_id = ? WHERE id = ?", otherCondo, dvr)
	if page := list(&systempb.ListStorageIncidentsRequest{Context: otherActor, IncidentId: id}); len(page.GetItems()) != 0 {
		t.Fatalf("transferred DVR also transferred its historical incident: %v", page)
	}
	page = list(&systempb.ListStorageIncidentsRequest{Context: actor, IncidentId: id})
	if item := page.GetItems()[0]; item.GetDvrName() != "" || item.GetMembers()[1].GetCameraId() != 0 ||
		item.GetMembers()[1].GetCameraName() != "" || item.GetMembers()[1].GetChannel() != 1 {
		t.Fatalf("catalog data escaped the historical scope: %v", item)
	}
}
