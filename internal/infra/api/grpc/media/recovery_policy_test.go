package media

import (
	"context"
	"testing"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	pb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type recoveryScheduleRepo struct {
	ports.RecordingScheduleRepository
	target ports.RecoveryTarget
	update ports.RecoveryUpdate
	setErr error
}

func (r *recoveryScheduleRepo) GetRecovery(_ context.Context, target ports.RecoveryTarget) (ports.RecoveryReport, error) {
	r.target = target
	return ports.RecoveryReport{
		Scope: target.Scope, CondominiumID: target.RequestCondominiumID,
		Mode: "inherit", EffectiveMode: "disabled", EffectiveSource: "condominium", Attempts24h: 2,
	}, nil
}

func (r *recoveryScheduleRepo) SetRecovery(_ context.Context, update ports.RecoveryUpdate) (ports.RecoveryReport, error) {
	r.update = update
	return ports.RecoveryReport{}, r.setErr
}

func TestGetRecordingRecoveryUsesRequestCondominium(t *testing.T) {
	ctx := context.Background()
	repo := &recoveryScheduleRepo{}
	h := NewMediaHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, repo, nil, nil, nil)
	req := &pb.GetRecordingRecoveryRequest{Scope: "global", Context: &commonpb.RequestContext{RoleId: 4, CondominiumId: 17}}
	res, err := h.GetRecordingRecovery(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetReport(); repo.target.RequestCondominiumID != 17 || got.GetCondominiumId() != 17 ||
		got.GetCapacityVisible() || got.GetEffectiveSource() != "condominium" || got.GetAttempts_24H() != 2 {
		t.Fatalf("target=%+v report=%+v", repo.target, got)
	}
	req.Context.CondominiumId = 0
	repo.target = ports.RecoveryTarget{}
	if _, err := h.GetRecordingRecovery(ctx, req); status.Code(err) != codes.PermissionDenied || repo.target != (ports.RecoveryTarget{}) {
		t.Fatalf("unscoped syndic reached repository or returned the wrong error: target=%+v err=%v", repo.target, err)
	}
}

func TestSetRecordingRecoveryMapsStaleEdit(t *testing.T) {
	ctx := context.Background()
	repo := &recoveryScheduleRepo{setErr: portscommon.ErrConflict}
	h := NewMediaHandler(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, repo, nil, nil, nil)
	req := &pb.SetRecordingRecoveryRequest{
		Context: &commonpb.RequestContext{UserId: 7, CondominiumId: 17},
		Scope:   "camera", TargetId: 44, CondominiumId: 3, DvrId: 4,
		Mode: "enabled", MaxSeconds: 120, Revision: 5,
	}
	if _, err := h.SetRecordingRecovery(ctx, req); status.Code(err) != codes.Aborted {
		t.Fatalf("got %v, want Aborted", err)
	}
	want := ports.RecoveryUpdate{
		RecoveryTarget: ports.RecoveryTarget{Scope: "camera", TargetID: 44, RequestCondominiumID: 17},
		CondominiumID:  3, DvrID: 4, Mode: "enabled", MaxSeconds: 120, Revision: 5, UserID: 7,
	}
	if repo.update != want {
		t.Fatalf("update=%+v want=%+v", repo.update, want)
	}
}
