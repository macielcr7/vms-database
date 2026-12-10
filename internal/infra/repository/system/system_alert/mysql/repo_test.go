package mysql

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type alertScanRow struct {
	err error
}

func (r alertScanRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	resourceType := sql.NullString{String: "camera", Valid: true}
	resourceID := sql.NullInt64{Int64: 9, Valid: true}
	ackBy := sql.NullInt64{Int64: 7, Valid: true}
	ackAt := sql.NullTime{Time: time.Date(2026, 3, 14, 10, 1, 0, 0, time.UTC), Valid: true}
	resolvedAt := sql.NullTime{Time: time.Date(2026, 3, 14, 10, 2, 0, 0, time.UTC), Valid: true}
	createdAt := time.Date(2026, 3, 14, 10, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 3, 14, 10, 3, 0, 0, time.UTC)

	*(dest[0].(*uint64)) = 5
	*(dest[1].(*string)) = "CAMERA_OFFLINE"
	*(dest[2].(*string)) = "high"
	*(dest[3].(*string)) = "Camera offline"
	*(dest[4].(*string)) = "camera 9 offline"
	*(dest[5].(*string)) = "vms-engine"
	*(dest[6].(*sql.NullString)) = resourceType
	*(dest[7].(*sql.NullInt64)) = resourceID
	*(dest[8].(*bool)) = true
	*(dest[9].(*sql.NullInt64)) = ackBy
	*(dest[10].(*sql.NullTime)) = ackAt
	*(dest[11].(*bool)) = true
	*(dest[12].(*sql.NullTime)) = resolvedAt
	*(dest[13].(*time.Time)) = createdAt
	*(dest[14].(*time.Time)) = updatedAt
	return nil
}

func TestNew(t *testing.T) {
	_ = New(nil)
}

func TestScanAlert_MapsFields(t *testing.T) {
	got, err := scanAlert(alertScanRow{})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got.ID != 5 || got.AlertType != "CAMERA_OFFLINE" || got.Severity != "high" {
		t.Fatalf("got=%+v", got)
	}
	if got.ResourceType == nil || *got.ResourceType != "camera" {
		t.Fatalf("resourceType=%v", got.ResourceType)
	}
	if got.ResourceID == nil || *got.ResourceID != 9 {
		t.Fatalf("resourceID=%v", got.ResourceID)
	}
	if got.AcknowledgedBy == nil || *got.AcknowledgedBy != 7 {
		t.Fatalf("ackBy=%v", got.AcknowledgedBy)
	}
	if got.AcknowledgedAt == nil || got.ResolvedAt == nil {
		t.Fatalf("ack/resolved timestamps missing")
	}
}

func TestScanAlert_MapsNotFound(t *testing.T) {
	_, err := scanAlert(alertScanRow{err: sql.ErrNoRows})
	if !errors.Is(err, portscommon.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
