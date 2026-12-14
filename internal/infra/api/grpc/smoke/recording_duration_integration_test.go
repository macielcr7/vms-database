//go:build integration

package smoke_test

import (
	"testing"
	"time"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	recordingmysql "github.com/macielcr7/vms-database/internal/infra/repository/media/recording/mysql"
)

func TestMySQLRecordingDuration(t *testing.T) {
	db := controlContentionFixture(t)
	_, dvr, camera := seedLiveScope(t, db)
	repo := recordingmysql.New(db)
	ctx := t.Context()
	end := time.Now().UTC().Truncate(time.Second)
	const token = "0123456789abcdef0123456789abcdef"
	create := func(gen uint64) uint64 {
		t.Helper()
		id := insertRPCFixture(t, db, `INSERT INTO recordings
 (dvr_id,camera_id,file_name,file_path,start_time,end_time,duration,status,continuation_generation,continuation_start_token)
 VALUES (?,?,'test.dav','test.dav',?,?,60,'processing',?,IF(?=0,NULL,?))`,
			dvr, camera, end.Add(-time.Minute), end, gen, gen, token)
		clearControlFixture(t, db, "DELETE FROM recordings WHERE id = ?", id)
		return id
	}
	check := func(id, want uint64) {
		t.Helper()
		r, err := repo.Get(ctx, id)
		if err != nil || r.DurationSeconds != 60 || (want == 0 && r.CapturedDurationMS != nil) || (want != 0 && (r.CapturedDurationMS == nil || *r.CapturedDurationMS != want)) {
			t.Fatalf("recording %d planned=%v captured=%v want=%d err=%v", id, r.DurationSeconds, r.CapturedDurationMS, want, err)
		}
	}
	id := create(0)
	check(id, 0)
	completed := "completed"
	for _, ms := range []uint64{59321, 50321} {
		if _, err := repo.Update(ctx, id, ports.RecordingUpdatePatch{Status: &completed, CapturedDurationMS: &ms}); err != nil {
			t.Fatal(err)
		}
		check(id, 59321)
	}
	next := create(2)
	ms := uint64(47516)
	update := ports.RecordingContinuationUpdate{Generation: 1, StartToken: token, Status: completed, CapturedDurationMS: &ms}
	for _, attempt := range []struct {
		gen               uint64
		token             string
		accepted, changed bool
	}{
		{1, token, false, false}, {2, "other", false, false}, {2, token, true, true}, {2, token, true, false},
	} {
		update.Generation, update.StartToken = attempt.gen, attempt.token
		out, err := repo.UpdateContinuation(ctx, next, update)
		if err != nil || out.Accepted != attempt.accepted || out.Changed != attempt.changed {
			t.Fatalf("attempt=%v result=%+v err=%v", attempt.gen, out, err)
		}
		if attempt.accepted {
			check(next, 47516)
			ms++
		} else {
			check(next, 0)
		}
	}
}
