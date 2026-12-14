package media

import (
	"testing"

	"github.com/macielcr7/vms-database/internal/domain/entity/media"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

func TestMediaEnumMappings(t *testing.T) {
	if got := mapRecordingTypeFromDB("motion"); got != commonpb.RecordingType_RECORDING_TYPE_MOTION {
		t.Fatalf("mapRecordingTypeFromDB(motion)=%v", got)
	}
	if db, err := mapRecordingTypeToDB(commonpb.RecordingType_RECORDING_TYPE_MOTION); err != nil || db != "motion" {
		t.Fatalf("mapRecordingTypeToDB(motion)=%q err=%v", db, err)
	}

	if got := mapRecordingStatusFromDB("completed"); got != commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED {
		t.Fatalf("mapRecordingStatusFromDB(completed)=%v", got)
	}
	if db, err := mapRecordingStatusToDB(commonpb.RecordingStatus_RECORDING_STATUS_FAILED); err != nil || db != "failed" {
		t.Fatalf("mapRecordingStatusToDB(failed)=%q err=%v", db, err)
	}

	if got := mapReplayStatusFromDB("downloading"); got != commonpb.ReplayStatus_REPLAY_STATUS_DOWNLOADING {
		t.Fatalf("mapReplayStatusFromDB(downloading)=%v", got)
	}
	if db, err := mapReplayStatusToDB(commonpb.ReplayStatus_REPLAY_STATUS_PENDING); err != nil || db != "pending" {
		t.Fatalf("mapReplayStatusToDB(pending)=%q err=%v", db, err)
	}

	if got := mapPeriodRecordingStatusFromDB("scheduled"); got != mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_SCHEDULED {
		t.Fatalf("mapPeriodRecordingStatusFromDB(scheduled)=%v", got)
	}
	if db, err := mapPeriodRecordingStatusToDB(mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_SCHEDULED); err != nil || db != "scheduled" {
		t.Fatalf("mapPeriodRecordingStatusToDB(scheduled)=%q err=%v", db, err)
	}

	if got := mapConversionStatusFromDB("queued"); got != commonpb.ConversionStatus_CONVERSION_STATUS_QUEUED {
		t.Fatalf("mapConversionStatusFromDB(queued)=%v", got)
	}
	if db, err := mapConversionStatusToDB(commonpb.ConversionStatus_CONVERSION_STATUS_SKIPPED); err != nil || db != "skipped" {
		t.Fatalf("mapConversionStatusToDB(skipped)=%q err=%v", db, err)
	}
}

func TestMapMediaRecordingSchedule_UsesEffectivePolicyFields(t *testing.T) {
	out := mapMediaRecordingSchedule(media.RecordingSchedule{
		ID:            501,
		DvrID:         10,
		CameraID:      21,
		UserID:        99,
		ScheduleName:  "Turno noite",
		ProfileID:     9,
		RetentionDays: 45,
		Enabled:       true,
		StartTime:     "22:00:00",
		EndTime:       "06:00:00",
		DaysOfWeek:    []uint32{1, 2, 3, 4, 5},
		Status:        "active",
	})
	if out.EffectiveProfileId == nil || out.GetEffectiveProfileId() != 9 {
		t.Fatalf("effective profile=%v", out.EffectiveProfileId)
	}
	if out.EffectiveRetentionDays == nil || out.GetEffectiveRetentionDays() != 45 {
		t.Fatalf("effective retention=%v", out.EffectiveRetentionDays)
	}
}

func TestMapMediaPeriodRecording_IncludesMediaState(t *testing.T) {
	out := mapMediaPeriodRecording(media.PeriodRecording{
		ID:         501,
		Status:     "completed",
		MediaState: media.MediaStateCaptureFailed,
	})
	if out.GetMediaState() != "capture_failed" {
		t.Fatalf("media_state=%q want capture_failed", out.GetMediaState())
	}
}
