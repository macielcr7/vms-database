//go:build integration

package smoke_test

import (
	"testing"
	"time"

	devicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	mysqlalert "github.com/macielcr7/vms-database/internal/infra/repository/system/system_alert/mysql"
)

func TestMySQLDeviceAvailability(t *testing.T) {
	db := controlContentionFixture(t)
	_, dvr, camera := seedLiveScope(t, db)
	start := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	end := start.Add(time.Minute)
	uc := devicehealth.ListUseCase{Repo: mysqlalert.New(db)}
	input := devicehealth.ListInput{ResourceType: "camera", ResourceID: camera, StartAt: &start, EndAt: &end, Limit: 1, Offset: 50}
	read := func() devicehealth.ListOutput {
		t.Helper()
		page, err := uc.Execute(t.Context(), input)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	if read().Availability != nil {
		t.Fatal("summary must be opt-in")
	}
	input.IncludeAvailability = true
	if a := read().Availability; a == nil || a.MeanResolutionSeconds != nil || a.LastResolutionAt != nil || a.LastFailureAt != nil {
		t.Fatalf("empty window: %+v", a)
	}
	add := func(kind, alert string, id uint64, opened time.Time) uint64 {
		t.Helper()
		key := insertRPCFixture(t, db, `INSERT INTO system_alerts (resource_type,resource_id,source,alert_type,severity,title,message,created_at,resolved,resolved_at)
       VALUES (?,?,'vms-engine',?,'high','test','test',?,1,?)`, kind, id, alert, opened, end)
		clearControlFixture(t, db, "DELETE FROM system_alerts WHERE id = ?", key)
		return key
	}
	add("camera", "CAMERA_OFFLINE", camera, start.Add(-time.Minute))
	id := add("camera", "CAMERA_OFFLINE", camera, start)
	add("camera", "UNRELATED", camera, start)
	add("dvr", "DVR_OFFLINE", dvr, start)
	for _, off := range []time.Duration{-1, 10, 20, 61} {
		event := insertRPCFixture(t, db, `INSERT INTO system_device_health_events
       (resource_type,resource_id,source,alert_type,severity,title,message,alert_id,event_type,state,occurred_at)
       VALUES ('camera',?,'vms-engine','CAMERA_OFFLINE','high','test','test',?,'repeated','open',?)`, camera, id, start.Add(off*time.Second))
		clearControlFixture(t, db, "DELETE FROM system_device_health_events WHERE id = ?", event)
	}
	page := read()
	a := page.Availability
	if len(page.Items) != 0 || a == nil || a.IncidentCount != 1 || a.RepeatCount != 2 || a.ResolvedCount != 2 ||
		a.MeanResolutionSeconds == nil || *a.MeanResolutionSeconds != 90 ||
		a.LastResolutionAt == nil || !a.LastResolutionAt.Equal(end) ||
		a.LastFailureAt == nil || !a.LastFailureAt.Equal(start.Add(20*time.Second)) {
		t.Fatalf("unexpected availability independent of pagination: %+v", a)
	}
}
