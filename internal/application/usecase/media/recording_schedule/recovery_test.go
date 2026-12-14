package recording_schedule

import (
	"context"
	"errors"
	"testing"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type recoveryRepoStub struct {
	target ports.RecoveryTarget
	update ports.RecoveryUpdate
}

func (r *recoveryRepoStub) GetRecovery(_ context.Context, target ports.RecoveryTarget) (ports.RecoveryReport, error) {
	r.target = target
	return ports.RecoveryReport{TargetID: target.TargetID}, nil
}

func (r *recoveryRepoStub) SetRecovery(_ context.Context, update ports.RecoveryUpdate) (ports.RecoveryReport, error) {
	r.update = update
	return ports.RecoveryReport{Revision: update.Revision + 1}, nil
}

func TestGetRecoveryUseCaseValidatesTarget(t *testing.T) {
	ctx := context.Background()
	uc := GetRecoveryUseCase{}
	for _, target := range []ports.RecoveryTarget{
		{Scope: "global", TargetID: 1},
		{Scope: "camera"},
		{Scope: "condominium"},
		{Scope: "dvr"},
		{Scope: "other", TargetID: 1},
	} {
		if _, err := uc.Execute(ctx, target); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("target=%+v: got %v, want ErrInvalidInput", target, err)
		}
	}
	fake := &recoveryRepoStub{}
	uc.Repo = fake
	target := ports.RecoveryTarget{Scope: "global", RequestCondominiumID: 23}
	if _, err := uc.Execute(ctx, target); err != nil || fake.target != target {
		t.Fatalf("target=%+v err=%v", fake.target, err)
	}
}

func TestSetRecoveryUseCaseValidatesPolicy(t *testing.T) {
	ctx := context.Background()
	fake := &recoveryRepoStub{}
	uc := SetRecoveryUseCase{Repo: fake}
	tests := []struct {
		name       string
		scope      string
		targetID   uint64
		userID     uint64
		mode       string
		maxSeconds uint32
		valid      bool
	}{
		{"zero limit", "camera", 1, 10, "enabled", 0, false},
		{"exceeds limit", "camera", 1, 10, "enabled", 3601, false},
		{"minimum limit", "camera", 1, 10, "enabled", 1, true},
		{"maximum limit", "dvr", 1, 10, "enabled", 3600, true},
		{"disabled requires zero", "condominium", 1, 10, "disabled", 1, false},
		{"inherit requires zero", "dvr", 1, 10, "inherit", 1, false},
		{"disable", "condominium", 1, 10, "disabled", 0, true},
		{"inherit", "camera", 1, 10, "inherit", 0, true},
		{"missing user", "camera", 1, 0, "enabled", 60, false},
		{"invalid mode", "camera", 1, 10, "automatic", 0, false},
		{"read-only", "global", 0, 10, "inherit", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake.update = ports.RecoveryUpdate{}
			update := ports.RecoveryUpdate{
				RecoveryTarget: ports.RecoveryTarget{Scope: tt.scope, TargetID: tt.targetID},
				UserID:         tt.userID, Mode: tt.mode, MaxSeconds: tt.maxSeconds, Revision: 4,
			}
			report, err := uc.Execute(ctx, update)
			if tt.valid {
				if err != nil || fake.update != update || report.Revision != 5 {
					t.Fatalf("update=%+v report=%+v err=%v", fake.update, report, err)
				}
			} else if !errors.Is(err, ErrInvalidInput) || fake.update != (ports.RecoveryUpdate{}) {
				t.Fatalf("invalid update reached repository or returned the wrong error: update=%+v err=%v", fake.update, err)
			}
		})
	}
}
