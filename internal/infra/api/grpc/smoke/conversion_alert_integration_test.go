//go:build integration

package smoke_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
)

type recoveryNotifier struct{ calls atomic.Uint32 }

func (n *recoveryNotifier) NotifyAlertResolved(_ context.Context, _ domainsystem.Alert) {
	n.calls.Add(1)
}

func TestMySQLConversionAlertRecovery(t *testing.T) {
	db := controlContentionFixture(t)
	_, dvr, camera := seedLiveScope(t, db)
	for _, tc := range []struct{ kind, table, other string }{
		{"recording", "recordings", "replay"},
		{"replay", "replay_sessions", "recording"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			completed := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
			old := completed.Add(-time.Minute)
			id := insertRPCFixture(t, db, `INSERT INTO `+tc.table+`
				(dvr_id,camera_id,file_name,file_path,start_time,end_time,status,conversion_status,
				 conversion_generation,conversion_completed_at,mp4_file_path,mp4_file_size,mp4_duration_seconds,original_deleted)
				VALUES (?,?,'test.dav','test.dav',?,?,'completed','completed',3,?,'test.mp4',32,60,0)`,
				dvr, camera, old, completed, completed)
			clearControlFixture(t, db, "DELETE FROM "+tc.table+" WHERE id = ?", id)
			addAlert := func(kind, typ, source string, updated time.Time) uint64 {
				t.Helper()
				alert := insertRPCFixture(t, db, `INSERT INTO system_alerts
					(resource_type,resource_id,source,alert_type,severity,title,message,created_at,updated_at)
					VALUES (?,?,?,?,'high','test','test',?,?)`, kind, id, source, typ, old, updated)
				clearControlFixture(t, db, "DELETE FROM system_alerts WHERE id = ?", alert)
				return alert
			}
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			failure := addAlert(tc.kind, "CONVERSION_FAILED", "vms-convert", completed)
			other := addAlert(tc.other, "CONVERSION_FAILED", "vms-convert", old)
			notifier := &recoveryNotifier{}
			recoverAlert := usecasealert.ResolveRecoveredConversionUseCase{
				Repo: mysqlalert.New(db), ResolvedNotifier: notifier,
			}
			input := portssystem.ConversionRecovery{ResourceType: tc.kind, ResourceID: id, Generation: 3}
			mustStayOpen := func(reason string) {
				t.Helper()
				if err := recoverAlert.Execute(ctx, input); err != nil || notifier.calls.Load() != 0 {
					t.Fatalf("%s: notifications=%d err=%v", reason, notifier.calls.Load(), err)
				}
			}
			exec("UPDATE system_alerts SET updated_at = ? WHERE id = ?", old, failure)
			mustStayOpen("cleanup not confirmed")
			exec("UPDATE "+tc.table+" SET original_deleted = 1 WHERE id = ?", id)
			input.Generation = 2
			mustStayOpen("stale generation")
			input.Generation = 3
			for _, at := range []time.Time{completed, completed.Add(time.Second)} {
				exec("UPDATE system_alerts SET updated_at = ? WHERE id = ?", at, failure)
				mustStayOpen("same-second or later failure")
			}
			exec("UPDATE system_alerts SET source = 'other', updated_at = ? WHERE id = ?", old, failure)
			mustStayOpen("different source")
			exec("UPDATE system_alerts SET source = 'vms-convert', acknowledged = 1, acknowledged_at = ?, updated_at = ? WHERE id = ?", old, old, failure)
			repair := addAlert(tc.kind, "STORAGE_WARNING", "vms-convert", old)
			mustStayOpen("repair pending")
			exec("UPDATE system_alerts SET resolved = 1 WHERE id = ?", repair)
			collectControlResults(t, runControlContenders(func(int) (bool, error) {
				return true, recoverAlert.Execute(ctx, input)
			}))
			if notifier.calls.Load() != 1 {
				t.Fatalf("notifications=%d, want one", notifier.calls.Load())
			}
			var ok bool
			err := db.QueryRowContext(ctx, `SELECT a.resolved AND a.acknowledged AND e.state = 'resolved'
				AND e.acknowledged_at = a.acknowledged_at AND e.resolved_at = a.resolved_at AND o.resolved = 0
				FROM system_alerts a JOIN system_events e ON e.alert_id = a.id
				JOIN system_alerts o ON o.id = ? WHERE a.id = ?`, other, failure).Scan(&ok)
			if err != nil || !ok {
				t.Fatalf("alert and event states consistent=%t err=%v", ok, err)
			}
		})
	}
}
