//go:build integration

package smoke_test

import (
	"database/sql"
	"fmt"
	"testing"
	"time"

	grpcsystem "github.com/macielcr7/vms-database/internal/infra/api/grpc/system"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestMySQLStorageIncidentIngestLifecycle(t *testing.T) {
	db := controlContentionFixture(t)
	ctx := t.Context()
	condo, dvr, firstCamera := seedLiveScope(t, db)
	binding := time.Now().UTC().Truncate(time.Second).Add(-14 * time.Hour)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	clearControlFixture(t, db, `DELETE FROM storage_incidents WHERE dvr_id=?`, dvr)
	clearControlFixture(t, db, `DELETE FROM system_alerts WHERE source='vms-engine' AND
 ((resource_type='dvr' AND resource_id=?) OR
  (resource_type='camera' AND resource_id IN (SELECT id FROM cameras WHERE dvr_id=?)))`, dvr, dvr)
	clearControlFixture(t, db, `DELETE FROM dvr_storage_health WHERE dvr_id=?`, dvr)

	cameraIDs := make([]uint64, 16)
	cameraIDs[0] = firstCamera
	exec("UPDATE dvrs SET status='active', updated_at=? WHERE id=?", binding, dvr)
	exec("UPDATE cameras SET status='active', recording_enabled=1, updated_at=? WHERE id=?", binding, firstCamera)
	for channel := 2; channel <= 16; channel++ {
		cameraIDs[channel-1] = insertRPCFixture(t, db, `INSERT INTO cameras(dvr_id,channel,name,status,recording_enabled,updated_at)
VALUES(?,?,?,'active',1,?)`, dvr, channel, fmt.Sprintf("incident-camera-%d", channel), binding)
	}
	first := time.Now().UTC().Truncate(time.Second).Add(-85 * time.Second)

	handler := grpcsystem.NewSystemHandler(nil, mysqlalert.New(db), nil, nil, nil, nil, nil, nil)
	reportScope := func(second int, recordingThrough int, reportCondo uint64) {
		t.Helper()
		channels := make([]*systempb.StorageChannel, 0, len(cameraIDs))
		for index := range cameraIDs {
			channels = append(channels, &systempb.StorageChannel{
				Channel: uint32(index + 1), Recording: index < recordingThrough, Expected: true,
			})
		}
		state, disks, failed := "unavailable", uint32(1), uint32(1)
		if recordingThrough >= 0 {
			state, failed = "healthy", 0
		}
		_, err := handler.ReportDeviceStorage(ctx, &systempb.ReportDeviceStorageRequest{
			Context: &commonpb.RequestContext{SourceService: "vms-engine", CondominiumId: reportCondo},
			DvrId:   dvr, ObservedAt: timestamppb.New(first.Add(time.Duration(second) * time.Second)),
			Storage: &systempb.DeviceStorage{State: state, DiskCount: disks, FailedDisks: failed, Channels: channels},
		})
		if err != nil {
			t.Fatalf("sample +%ds: %v", second, err)
		}
	}
	report := func(second int, recordingThrough int) { reportScope(second, recordingThrough, condo) }
	report(0, -1)
	report(6, -1)
	report(12, -1)
	report(18, -1)

	var incidentID, revision, members, openMembers, events uint64
	if err := db.QueryRowContext(ctx, `SELECT id,revision FROM storage_incidents
WHERE dvr_id=? AND condominium_id=? AND recovered_at IS NULL`, dvr, condo).Scan(&incidentID, &revision); err != nil {
		t.Fatalf("incident after 17 active alerts: %v", err)
	}
	assertMembership := func(wantTotal, wantOpen int) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(ended_at IS NULL),0)
FROM storage_incident_members WHERE incident_id=?`, incidentID).Scan(&members, &openMembers); err != nil ||
			members != uint64(wantTotal) || openMembers != uint64(wantOpen) {
			t.Fatalf("members total/open=%d/%d want=%d/%d err=%v", members, openMembers, wantTotal, wantOpen, err)
		}
	}
	assertEvents := func(want int) {
		t.Helper()
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_incident_events WHERE incident_id=?`, incidentID).Scan(&events); err != nil || events != uint64(want) {
			t.Fatalf("event count=%d want=%d err=%v", events, want, err)
		}
	}
	assertMembership(17, 17)
	assertEvents(1)
	if revision != 1 {
		t.Fatalf("opened incident revision=%d, want 1", revision)
	}
	var dvrMembers, cameraMembers, badStartTimes uint64
	if err := db.QueryRowContext(ctx, `SELECT
SUM(camera_id=0 AND channel=0),SUM(camera_id<>0 AND channel BETWEEN 1 AND 16),
SUM(m.started_at<>a.created_at)
FROM storage_incident_members m JOIN system_alerts a ON a.id=m.alert_id WHERE m.incident_id=?`, incidentID).
		Scan(&dvrMembers, &cameraMembers, &badStartTimes); err != nil || dvrMembers != 1 || cameraMembers != 16 || badStartTimes != 0 {
		t.Fatalf("initial members dvr/camera/bad-start=%d/%d/%d err=%v", dvrMembers, cameraMembers, badStartTimes, err)
	}
	var manuallyResolvedAlert uint64
	if err := db.QueryRowContext(ctx, `SELECT a.id FROM storage_incident_members m
JOIN system_alerts a ON a.id=m.alert_id WHERE m.incident_id=? AND a.resource_type='camera'
ORDER BY a.resource_id LIMIT 1`, incidentID).Scan(&manuallyResolvedAlert); err != nil {
		t.Fatal(err)
	}

	// A DVR move cannot transfer the active old-scope alert set to a new
	// condominium, even if those alerts would otherwise pass freshness checks.
	otherCondo := insertRPCFixture(t, db, "INSERT INTO condominiums(name) VALUES (?)", fmt.Sprintf("incident-new-scope-%d", time.Now().UnixNano()))
	clearControlFixture(t, db, "DELETE FROM condominiums WHERE id=?", otherCondo)
	clearControlFixture(t, db, "UPDATE dvrs SET condominium_id=? WHERE id=?", condo, dvr)
	exec("UPDATE dvrs SET condominium_id=?,updated_at=? WHERE id=?", otherCondo, first.Add(22*time.Second), dvr)
	reportScope(24, -1, otherCondo)
	var foreignIncidents uint64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_incidents WHERE dvr_id=? AND condominium_id=?`, dvr, otherCondo).Scan(&foreignIncidents); err != nil || foreignIncidents != 0 {
		t.Fatalf("old-scope alerts imported after condo move: count=%d err=%v", foreignIncidents, err)
	}
	exec("UPDATE dvrs SET condominium_id=?,updated_at=? WHERE id=?", condo, first.Add(25*time.Second), dvr)
	exec("UPDATE system_alerts SET resolved=1,resolved_at=UTC_TIMESTAMP(6) WHERE id=?", manuallyResolvedAlert)

	// A repeated sample has no membership change and must not revise or append.
	if err := db.QueryRowContext(ctx, `SELECT revision FROM storage_incidents WHERE id=?`, incidentID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	report(27, -1)
	var manuallyEnded, falseRecovery sql.NullTime
	if err := db.QueryRowContext(ctx, `SELECT m.ended_at,i.recovered_at FROM storage_incident_members m
JOIN storage_incidents i ON i.id=m.incident_id WHERE m.incident_id=? AND m.alert_id=?`, incidentID, manuallyResolvedAlert).
		Scan(&manuallyEnded, &falseRecovery); err != nil || manuallyEnded.Valid || falseRecovery.Valid {
		t.Fatalf("manual alert resolution ended the member or incident: member=%v incident=%v err=%v", manuallyEnded, falseRecovery, err)
	}
	assertEvents(1)
	var repeatedRevision uint64
	if err := db.QueryRowContext(ctx, `SELECT revision FROM storage_incidents WHERE id=?`, incidentID).Scan(&repeatedRevision); err != nil || repeatedRevision != revision {
		t.Fatalf("repeated sample revision=%d want=%d err=%v", repeatedRevision, revision, err)
	}

	exec(`UPDATE storage_incidents SET muted_until=UTC_TIMESTAMP(6)+INTERVAL 5 MINUTE WHERE id=?`, incidentID)
	report(33, 8)
	report(39, 8)
	assertMembership(17, 8)
	assertEvents(2)
	var action string
	var notification bool
	if err := db.QueryRowContext(ctx, `SELECT action,notification FROM storage_incident_events
WHERE incident_id=? ORDER BY id DESC LIMIT 1`, incidentID).Scan(&action, &notification); err != nil || action != "updated" || notification {
		t.Fatalf("muted update action/notification=%q/%v err=%v", action, notification, err)
	}

	// An actual change after mute expiry produces one notification event.
	exec(`UPDATE storage_incidents SET muted_until=UTC_TIMESTAMP(6)-INTERVAL 1 SECOND WHERE id=?`, incidentID)
	report(45, 12)
	report(51, 12)
	assertMembership(17, 4)
	assertEvents(3)
	if err := db.QueryRowContext(ctx, `SELECT action,notification FROM storage_incident_events
WHERE incident_id=? ORDER BY id DESC LIMIT 1`, incidentID).Scan(&action, &notification); err != nil || action != "updated" || !notification {
		t.Fatalf("expired-mute update action/notification=%q/%v err=%v", action, notification, err)
	}
	var beforeRepeat uint64
	if err := db.QueryRowContext(ctx, `SELECT revision FROM storage_incidents WHERE id=?`, incidentID).Scan(&beforeRepeat); err != nil {
		t.Fatal(err)
	}
	report(57, 12)
	assertEvents(3)
	var afterRepeat uint64
	if err := db.QueryRowContext(ctx, `SELECT revision FROM storage_incidents WHERE id=?`, incidentID).Scan(&afterRepeat); err != nil || afterRepeat != beforeRepeat {
		t.Fatalf("expired-mute repeated revision=%d want=%d err=%v", afterRepeat, beforeRepeat, err)
	}

	report(63, 16)
	report(69, 16)
	assertMembership(17, 0)
	assertEvents(4)
	var recoveredAt sql.NullTime
	if err := db.QueryRowContext(ctx, `SELECT recovered_at,revision FROM storage_incidents WHERE id=?`, incidentID).Scan(&recoveredAt, &revision); err != nil || !recoveredAt.Valid || revision != 4 {
		t.Fatalf("recovered_at/revision=%v/%d err=%v", recoveredAt, revision, err)
	}
	var badEndTimes uint64
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM storage_incident_members m
JOIN system_alerts a ON a.id=m.alert_id WHERE m.incident_id=?
AND (m.ended_at IS NULL OR m.ended_at<>a.resolved_at)`, incidentID).Scan(&badEndTimes); err != nil || badEndTimes != 0 {
		t.Fatalf("member end timestamps mismatched alert resolution: count=%d err=%v", badEndTimes, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT action,notification FROM storage_incident_events
WHERE incident_id=? ORDER BY id DESC LIMIT 1`, incidentID).Scan(&action, &notification); err != nil || action != "recovered" || !notification {
		t.Fatalf("recovery action/notification=%q/%v err=%v", action, notification, err)
	}
}
