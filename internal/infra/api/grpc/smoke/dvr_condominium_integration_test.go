//go:build integration

package smoke_test

import (
	"context"
	"testing"
	"time"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	catalogpb "github.com/macielcr7/vms-proto-go/gen/database/catalog"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// TestSmoke_VmsDatabaseDvrCondominium uses only synthetic catalog entries.
func TestSmoke_VmsDatabaseDvrCondominium(t *testing.T) {
	db, conn := rpcLimitsFixture(t)
	client := catalogpb.NewVmsDatabaseCatalogServiceClient(conn)
	system := systempb.NewVmsDatabaseSystemServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	other, destination, _ := seedLiveScope(t, db)
	origin, dvr, camera := seedLiveScope(t, db)
	admin := seedReceptionActor(t, db, 1, 0)
	from := seedReceptionActor(t, db, 4, origin)
	to := seedReceptionActor(t, db, 4, other)
	operator := seedReceptionActor(t, db, 2, 0)
	forged := &commonpb.RequestContext{SourceService: "vms-gateway", UserId: from.UserId, RoleId: 1}
	zero := uint64(0)
	request := func(actor *commonpb.RequestContext, target *uint64, clear bool) *catalogpb.UpdateDvrRequest {
		return &catalogpb.UpdateDvrRequest{Context: actor, DvrId: dvr, CondominiumId: target, ClearCondominium: clear}
	}
	check := func(req *catalogpb.UpdateDvrRequest, code codes.Code, expected uint64) {
		t.Helper()
		out, err := client.UpdateDvr(ctx, req)
		if status.Code(err) != code {
			t.Fatalf("code=%v want=%v error=%v", status.Code(err), code, err)
		}
		if code == codes.FailedPrecondition && status.Convert(err).Message() != "dvr_condominium_in_use" {
			t.Fatalf("conflict=%v", err)
		}
		if err == nil && (out.GetDvr().GetId() != dvr || out.GetDvr().GetCondominiumId() != expected) {
			t.Fatalf("response condominium=%d want=%d", out.GetDvr().GetCondominiumId(), expected)
		}
		var saved uint64
		if err := db.QueryRowContext(ctx, "SELECT COALESCE(condominium_id,0) FROM dvrs WHERE id=?", dvr).Scan(&saved); err != nil || saved != expected {
			t.Fatalf("stored=%d want=%d error=%v", saved, expected, err)
		}
	}
	check(request(nil, &other, false), codes.PermissionDenied, origin)
	check(request(operator, &other, false), codes.PermissionDenied, origin)
	check(request(forged, &other, false), codes.PermissionDenied, origin)
	check(request(to, &other, false), codes.NotFound, origin)
	check(request(from, &other, false), codes.PermissionDenied, origin)
	check(request(from, nil, true), codes.PermissionDenied, origin)
	check(request(from, &origin, false), codes.OK, origin)
	check(request(admin, &zero, false), codes.InvalidArgument, origin)
	check(request(admin, &origin, true), codes.InvalidArgument, origin)
	if _, err := db.ExecContext(ctx, "UPDATE condominiums SET status='inactive' WHERE id=?", other); err != nil {
		t.Fatal(err)
	}
	check(request(admin, &other, false), codes.InvalidArgument, origin)
	if _, err := db.ExecContext(ctx, "UPDATE condominiums SET status='active' WHERE id=?", other); err != nil {
		t.Fatal(err)
	}

	// Preconfigured empty channels can follow a DVR. Repeating the same
	// assignment, clearing it or editing another field must remain idempotent.
	check(request(admin, &other, false), codes.OK, other)
	check(request(admin, &other, false), codes.OK, other)
	check(request(admin, nil, false), codes.OK, other)
	check(request(from, nil, false), codes.NotFound, other)
	check(request(admin, nil, true), codes.OK, 0)
	check(request(admin, nil, true), codes.OK, 0)
	check(request(to, &other, false), codes.NotFound, 0)
	check(request(admin, &origin, false), codes.OK, origin)

	var original string
	if err := db.QueryRowContext(ctx, "SELECT name FROM dvrs WHERE id=?", dvr).Scan(&original); err != nil {
		t.Fatal(err)
	}
	name := "should not be persisted"
	combined := request(admin, &other, false)
	combined.Name = &name
	live := seedLiveSession(t, db, dvr, camera, time.Now().Add(time.Minute))
	check(combined, codes.FailedPrecondition, origin)
	check(request(admin, nil, true), codes.FailedPrecondition, origin)
	check(request(admin, &origin, false), codes.OK, origin)
	if _, err := db.ExecContext(ctx, "DELETE FROM live_stream_sessions WHERE id=?", live); err != nil {
		t.Fatal(err)
	}
	check(request(admin, &origin, false), codes.OK, origin)

	// Evidence can survive removal of the camera that first owned it.
	evidence := insertRPCFixture(t, db, "INSERT INTO media_snapshots (asset_kind,asset_id,dvr_id,camera_id,user_id,file_name,file_path,content_type) VALUES ('recording',1,?,0,?,'fixture','fixture','image/jpeg')", dvr, admin.UserId)
	clearControlFixture(t, db, "DELETE FROM media_snapshots WHERE id=?", evidence)
	check(combined, codes.FailedPrecondition, origin)
	if _, err := db.ExecContext(ctx, "DELETE FROM media_snapshots WHERE id=?", evidence); err != nil {
		t.Fatal(err)
	}

	// A stopped player leaves hourly history even without live demand.
	if _, err := db.ExecContext(ctx, `INSERT INTO system_camera_video_reception_hours
 (camera_id,hour_start,profile,window_count,received_packets,last_observed_at)
 VALUES (?,DATE_FORMAT(UTC_TIMESTAMP(),'%Y-%m-%d %H:00:00'),'sub',1,200,UTC_TIMESTAMP(6))`, camera); err != nil {
		t.Fatal(err)
	}
	check(combined, codes.FailedPrecondition, origin)
	check(request(admin, nil, true), codes.FailedPrecondition, origin)
	var savedName string
	if err := db.QueryRowContext(ctx, "SELECT name FROM dvrs WHERE id=?", dvr).Scan(&savedName); err != nil || savedName != original {
		t.Fatalf("non-atomic transfer: error=%v", err)
	}
	channel := uint32(2)
	if _, err := client.UpdateCamera(ctx, &catalogpb.UpdateCameraRequest{Context: admin, CameraId: camera, DvrId: &destination, Channel: &channel}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("camera reassignment: %v", err)
	}
	history, err := system.ListVideoReception(ctx, &systempb.ListVideoReceptionRequest{Context: from, CameraId: camera, Days: 1})
	if err != nil || len(history.GetItems()) != 1 {
		t.Fatalf("original scope lost history: %v", err)
	}
	if _, err := system.ListVideoReception(ctx, &systempb.ListVideoReceptionRequest{Context: to, CameraId: camera, Days: 1}); status.Code(err) != codes.NotFound {
		t.Fatalf("destination scope: %v", err)
	}
}
