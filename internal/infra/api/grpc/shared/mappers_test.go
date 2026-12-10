package shared

import (
	"testing"

	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
)

func TestMapDvrStatus_RoundTrip(t *testing.T) {
	cases := []struct {
		pb   commonpb.DvrStatus
		db   string
		back commonpb.DvrStatus
	}{
		{commonpb.DvrStatus_DVR_STATUS_UNSPECIFIED, "", commonpb.DvrStatus_DVR_STATUS_UNSPECIFIED},
		{commonpb.DvrStatus_DVR_STATUS_ACTIVE, "active", commonpb.DvrStatus_DVR_STATUS_ACTIVE},
		{commonpb.DvrStatus_DVR_STATUS_INACTIVE, "inactive", commonpb.DvrStatus_DVR_STATUS_INACTIVE},
		{commonpb.DvrStatus_DVR_STATUS_ERROR, "error", commonpb.DvrStatus_DVR_STATUS_ERROR},
		{commonpb.DvrStatus_DVR_STATUS_OFFLINE, "offline", commonpb.DvrStatus_DVR_STATUS_OFFLINE},
	}

	for _, c := range cases {
		db, err := MapDvrStatusToDB(c.pb)
		if err != nil {
			t.Fatalf("MapDvrStatusToDB(%v) err=%v", c.pb, err)
		}
		if db != c.db {
			t.Fatalf("MapDvrStatusToDB(%v)=%q, want %q", c.pb, db, c.db)
		}
		if got := MapDvrStatusFromDB(c.db); got != c.back {
			t.Fatalf("MapDvrStatusFromDB(%q)=%v, want %v", c.db, got, c.back)
		}
	}
}

func TestMapCameraStatus_RoundTrip(t *testing.T) {
	cases := []struct {
		pb   commonpb.CameraStatus
		db   string
		back commonpb.CameraStatus
	}{
		{commonpb.CameraStatus_CAMERA_STATUS_UNSPECIFIED, "", commonpb.CameraStatus_CAMERA_STATUS_UNSPECIFIED},
		{commonpb.CameraStatus_CAMERA_STATUS_ACTIVE, "active", commonpb.CameraStatus_CAMERA_STATUS_ACTIVE},
		{commonpb.CameraStatus_CAMERA_STATUS_INACTIVE, "inactive", commonpb.CameraStatus_CAMERA_STATUS_INACTIVE},
		{commonpb.CameraStatus_CAMERA_STATUS_ERROR, "error", commonpb.CameraStatus_CAMERA_STATUS_ERROR},
		{commonpb.CameraStatus_CAMERA_STATUS_OFFLINE, "offline", commonpb.CameraStatus_CAMERA_STATUS_OFFLINE},
	}
	for _, c := range cases {
		db, err := MapCameraStatusToDB(c.pb)
		if err != nil {
			t.Fatalf("MapCameraStatusToDB(%v) err=%v", c.pb, err)
		}
		if db != c.db {
			t.Fatalf("MapCameraStatusToDB(%v)=%q, want %q", c.pb, db, c.db)
		}
		if got := MapCameraStatusFromDB(c.db); got != c.back {
			t.Fatalf("MapCameraStatusFromDB(%q)=%v, want %v", c.db, got, c.back)
		}
	}
}

func TestMapStreamType_RoundTrip(t *testing.T) {
	cases := []struct {
		pb   commonpb.StreamType
		db   string
		back commonpb.StreamType
	}{
		{commonpb.StreamType_STREAM_TYPE_UNSPECIFIED, "", commonpb.StreamType_STREAM_TYPE_UNSPECIFIED},
		{commonpb.StreamType_STREAM_TYPE_MAIN, "main", commonpb.StreamType_STREAM_TYPE_MAIN},
		{commonpb.StreamType_STREAM_TYPE_SUB, "sub", commonpb.StreamType_STREAM_TYPE_SUB},
	}
	for _, c := range cases {
		db, err := MapStreamTypeToDB(c.pb)
		if err != nil {
			t.Fatalf("MapStreamTypeToDB(%v) err=%v", c.pb, err)
		}
		if db != c.db {
			t.Fatalf("MapStreamTypeToDB(%v)=%q, want %q", c.pb, db, c.db)
		}
		if got := MapStreamTypeFromDB(c.db); got != c.back {
			t.Fatalf("MapStreamTypeFromDB(%q)=%v, want %v", c.db, got, c.back)
		}
	}
}
