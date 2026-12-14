package mysql

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestSetRecoveryRejectsStaleOrOutOfScopeEdits(t *testing.T) {
	update := ports.RecoveryUpdate{
		RecoveryTarget: ports.RecoveryTarget{Scope: "camera", TargetID: 44, RequestCondominiumID: 17},
		CondominiumID:  17, DvrID: 12, Mode: "enabled", MaxSeconds: 120, Revision: 5, UserID: 9,
	}
	tests := []struct {
		name       string
		catalogDVR uint64
		policy     *sqlmock.Rows
		wantErr    error
	}{
		{"camera outside tenant", 0, nil, portscommon.ErrNotFound},
		{"camera moved to another DVR", 13, nil, portscommon.ErrConflict},
		{"revision changed", 12, recoveryPolicyRows().AddRow(17, 12, "inherit", 0, 6), portscommon.ErrConflict},
		{"policy belongs to old ancestry", 12, recoveryPolicyRows().AddRow(3, 10, "enabled", 65, 5), portscommon.ErrConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, mock := newRecoveryMock(t)
			mock.ExpectBegin()
			target := sqlmock.NewRows([]string{"name", "condominium_id", "dvr_id"})
			if tt.catalogDVR != 0 {
				target.AddRow("Lobby", 17, tt.catalogDVR)
			}
			mock.ExpectQuery(`FROM cameras c JOIN dvrs d ON d.id=c.dvr_id WHERE c.id=\? AND \(\?=0 OR d.condominium_id=\?\) FOR UPDATE`).
				WithArgs(44, 17, 17).
				WillReturnRows(target)
			if tt.policy != nil {
				mock.ExpectQuery(`FROM recording_recovery_policies WHERE scope=\? AND target_id=\?`).
					WithArgs("camera", 44).
					WillReturnRows(tt.policy)
			}
			mock.ExpectRollback()
			if _, err := repo.SetRecovery(context.Background(), update); !errors.Is(err, tt.wantErr) {
				t.Fatalf("got %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetRecoveryGlobalWithCondominiumScope(t *testing.T) {
	repo, mock := newRecoveryMock(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM recording_recovery_policies`).
		WithArgs(17, 0, 0, 0, 0, 17).
		WillReturnRows(sqlmock.NewRows([]string{"mode", "scope", "max_seconds"}).AddRow("enabled", "condominium", 120))
	mock.ExpectQuery(`LEFT JOIN recording_recovery_runtime`).
		WillReturnRows(sqlmock.NewRows([]string{"known", "limit", "max", "camera_ids", "conversion"}).
			AddRow(true, 8, 90, []byte("[10]"), true))
	mock.ExpectQuery(`FROM recording_recovery_slots`).
		WillReturnRows(sqlmock.NewRows([]string{"queued", "condominium_id", "dvr_id", "camera_id"}).
			AddRow(true, 17, 12, 44).
			AddRow(false, 17, 13, 45).
			AddRow(true, 21, 20, 40).
			AddRow(false, nil, 23, 41))
	mock.ExpectQuery(`FROM period_recordings p`).
		WithArgs(17, 17, 0, 0, 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"attempts", "failed", "recovered", "avg_seconds"}).AddRow(5, 2, 1, 43))
	mock.ExpectCommit()
	report, err := repo.GetRecovery(context.Background(), ports.RecoveryTarget{Scope: "global", RequestCondominiumID: 17})
	if err != nil {
		t.Fatal(err)
	}
	want := ports.RecoveryReport{
		Scope: "global", CondominiumID: 17, Mode: "inherit",
		EffectiveMode: "enabled", EffectiveSource: "condominium", EffectiveMaxSeconds: 90,
		RuntimeKnown: true, SchedulerMaxSeconds: 90, Restricted: true, Allowed: true, ConversionEnabled: true,
		Queued: 1, Running: 1, Attempts24h: 5, Failed24h: 2, Recovered24h: 1, AvgSeconds24h: 43,
	}
	if report != want {
		t.Fatalf("report=%+v want=%+v", report, want)
	}
}

func TestSetRecoveryReparentsPolicyWithoutReusingRevision(t *testing.T) {
	repo, mock := newRecoveryMock(t)
	mock.ExpectBegin()
	mock.ExpectQuery(`FROM cameras c JOIN dvrs d ON d.id=c.dvr_id WHERE c.id=\? AND \(\?=0 OR d.condominium_id=\?\) FOR UPDATE`).
		WithArgs(44, 17, 17).
		WillReturnRows(sqlmock.NewRows([]string{"name", "condominium_id", "dvr_id"}).AddRow("Lobby", 17, 12))
	mock.ExpectQuery(`FROM recording_recovery_policies WHERE scope=\? AND target_id=\?`).
		WithArgs("camera", 44).
		WillReturnRows(recoveryPolicyRows().AddRow(3, 10, "enabled", 65, 5))
	mock.ExpectExec(`UPDATE recording_recovery_policies SET condominium_id=\?, dvr_id=\?, mode=\?, max_seconds=\?, revision=revision\+1, updated_by=\?, updated_at=UTC_TIMESTAMP\(6\) WHERE scope=\? AND target_id=\? AND revision=\?`).
		WithArgs(17, 12, "inherit", 0, 9, "camera", 44, 5).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`FROM recording_recovery_policies`).
		WithArgs(17, 44, 12, 12, 12, 17).
		WillReturnRows(sqlmock.NewRows([]string{"mode", "scope", "max_seconds"}).AddRow("disabled", "dvr", 0))
	mock.ExpectQuery(`LEFT JOIN recording_recovery_runtime`).
		WillReturnRows(sqlmock.NewRows([]string{"known", "limit", "max", "camera_ids", "conversion"}).
			AddRow(true, 8, 90, []byte("[]"), true))
	mock.ExpectQuery("LEFT JOIN dvr_storage_health").WithArgs(12, 17).WillReturnRows(sqlmock.NewRows([]string{"state", "observed", "last", "last_at", "veto"}).AddRow("unknown", nil, "unavailable", nil, true))
	mock.ExpectQuery(`FROM recording_recovery_slots`).
		WillReturnRows(sqlmock.NewRows([]string{"queued", "condominium_id", "dvr_id", "camera_id"}).AddRow(true, 17, 12, 45))
	mock.ExpectQuery(`FROM period_recordings p`).
		WithArgs(17, 17, 12, 12, 44, 44).
		WillReturnRows(sqlmock.NewRows([]string{"attempts", "failed", "recovered", "avg_seconds"}).AddRow(0, 0, 0, 0))
	mock.ExpectCommit()
	report, err := repo.SetRecovery(context.Background(), ports.RecoveryUpdate{
		RecoveryTarget: ports.RecoveryTarget{Scope: "camera", TargetID: 44, RequestCondominiumID: 17},
		CondominiumID:  17, DvrID: 12, Mode: "inherit", UserID: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !report.DVRBusy || !report.RecoveryBlocked || report.LastConclusiveState != "unavailable" || report.Queued != 0 {
		t.Fatalf("same DVR, distinct camera: %+v", report)
	}
	if report.Mode != "inherit" || report.Revision != 6 || report.EffectiveMode != "disabled" ||
		report.EffectiveSource != "dvr" || report.EffectiveMaxSeconds != 0 {
		t.Fatalf("report=%+v", report)
	}
}

func TestLoadRecoveryRuntimeKeepsRestrictionsIndependentOfTargetType(t *testing.T) {
	tests := []struct {
		name       string
		known      bool
		cameraID   uint64
		allowlist  []byte
		restricted bool
		allowed    bool
	}{
		{"missing or stale", false, 44, nil, false, true},
		{"unrestricted", true, 44, []byte("[]"), false, true},
		{"camera allowed", true, 44, []byte("[44]"), true, true},
		{"camera excluded", true, 44, []byte("[3,21]"), true, false},
		{"aggregate has no camera", true, 0, []byte("[3,21]"), true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, mock := newRecoveryMock(t)
			mock.ExpectBegin()
			mock.ExpectQuery(`LEFT JOIN recording_recovery_runtime runtime ON runtime.id=singleton.id AND runtime.observed_at >= UTC_TIMESTAMP\(6\) - INTERVAL 180 SECOND`).
				WillReturnRows(sqlmock.NewRows([]string{"known", "limit", "max", "camera_ids", "conversion"}).
					AddRow(tt.known, 8, 300, tt.allowlist, true))
			mock.ExpectRollback()
			ctx := context.Background()
			tx, err := repo.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			var report ports.RecoveryReport
			if err := loadRecoveryRuntime(ctx, tx, &report, tt.cameraID); err != nil {
				t.Fatal(err)
			}
			if report.RuntimeKnown != tt.known || report.Restricted != tt.restricted || report.Allowed != tt.allowed || !report.ConversionEnabled {
				t.Fatalf("report=%+v", report)
			}
		})
	}
}

func recoveryPolicyRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"condominium_id", "dvr_id", "mode", "max_seconds", "revision"})
}

func newRecoveryMock(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return New(&mysqldb.DB{DB: db}), mock
}
