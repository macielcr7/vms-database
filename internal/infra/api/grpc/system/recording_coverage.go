package system

import (
	"context"
	"errors"

	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *SystemHandler) ReconcileRecordingCoverage(ctx context.Context, req *systempb.ReconcileRecordingCoverageRequest) (*systempb.ReconcileRecordingCoverageResponse, error) {
	rc := req.GetContext()
	if rc.GetSourceService() != "vms-scheduler" || rc.GetCondominiumId() != 0 || rc.GetUserId() != 0 || rc.GetRoleId() != 0 {
		return nil, status.Error(codes.PermissionDenied, "global scheduler context required")
	}
	summary, err := h.ucCoverage.Execute(ctx, req.GetLimit(), req.GetGraceSeconds(), domain.AutoRecoveryPolicy{
		Limit: req.GetAutoRecoveryLimit(), MaxSeconds: req.GetAutoRecoveryMaxSeconds(),
		CameraIDs: req.GetAutoRecoveryCameraIds(),
	})
	switch {
	case errors.Is(err, usecasealert.ErrInvalidInput):
		return nil, status.Error(codes.InvalidArgument, "invalid coverage limits")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, status.FromContextError(err).Err()
	case err != nil:
		return nil, status.Error(codes.Internal, "failed to evaluate recording coverage")
	}
	return &systempb.ReconcileRecordingCoverageResponse{
		Checked: summary.Checked, Opened: summary.Opened, Resolved: summary.Resolved, Deferred: summary.Deferred,
		RecoveryRequested: summary.RecoveryRequested, RecoveryDeferred: summary.RecoveryDeferred,
	}, nil
}
