package mysql

import (
	"testing"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

func TestOccurrenceRecoveryReason(t *testing.T) {
	now := time.Date(2026, time.December, 14, 12, 0, 0, 0, time.UTC)
	base := occurrence{
		camera: 7, end: now.Add(-time.Minute), now: now,
		eligible: true, policy: domain.AutoRecoveryPolicy{Limit: 2, MaxSeconds: 60},
	}
	tests := []struct {
		name    string
		run     occurrence
		catalog coverageCatalog
		age     time.Duration
		want    string
	}{
		{name: "scheduler disabled", run: occurrence{camera: 7}, want: domain.CoverageRecoverySchedulerDisabled},
		{name: "camera excluded by scheduler", run: occurrence{camera: 7, policy: domain.AutoRecoveryPolicy{Limit: 2, MaxSeconds: 60, CameraIDs: []uint64{8}}}, want: domain.CoverageRecoveryCameraNotAllowed},
		{name: "camera unavailable", run: func() occurrence { r := base; r.eligible = false; return r }(), want: domain.CoverageRecoveryCameraNotAllowed},
		{name: "pending media", run: base, catalog: coverageCatalog{pending: true}, want: domain.CoverageRecoveryPendingMedia},
		{name: "expired recovery window", run: base, age: 25 * time.Hour, want: domain.CoverageRecoveryExpired},
		{name: "other undecided recovery", run: base, want: domain.CoverageRecoveryUncertain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.run.recoveryReason(tt.catalog, tt.age); got != tt.want {
				t.Fatalf("recoveryReason()=%q want %q", got, tt.want)
			}
		})
	}
}
