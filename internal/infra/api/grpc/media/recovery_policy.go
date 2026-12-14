package media

import (
	"context"
	"errors"

	schedule "github.com/macielcr7/vms-database/internal/application/usecase/media/recording_schedule"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	pb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (h *MediaHandler) GetRecordingRecovery(ctx context.Context, req *pb.GetRecordingRecoveryRequest) (*pb.GetRecordingRecoveryResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, status.Error(codes.PermissionDenied, "invalid condominium scope")
	}
	if h.ucGetRecovery.Repo == nil {
		return nil, status.Error(codes.Unavailable, "recording recovery unavailable")
	}
	report, err := h.ucGetRecovery.Execute(ctx, ports.RecoveryTarget{
		Scope: req.GetScope(), TargetID: req.GetTargetId(), RequestCondominiumID: condominiumID,
	})
	if err != nil {
		return nil, mapRecordingRecoveryError(err)
	}
	return &pb.GetRecordingRecoveryResponse{Report: mapRecordingRecovery(report)}, nil
}

func (h *MediaHandler) SetRecordingRecovery(ctx context.Context, req *pb.SetRecordingRecoveryRequest) (*pb.SetRecordingRecoveryResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	condominiumID, err := grpcshared.ResolveCondominiumScope(req.GetContext(), 0)
	if err != nil {
		return nil, status.Error(codes.PermissionDenied, "invalid condominium scope")
	}
	if h.ucSetRecovery.Repo == nil {
		return nil, status.Error(codes.Unavailable, "recording recovery unavailable")
	}
	report, err := h.ucSetRecovery.Execute(ctx, ports.RecoveryUpdate{
		RecoveryTarget: ports.RecoveryTarget{
			Scope: req.GetScope(), TargetID: req.GetTargetId(), RequestCondominiumID: condominiumID,
		},
		CondominiumID: req.GetCondominiumId(), DvrID: req.GetDvrId(), Mode: req.GetMode(),
		MaxSeconds: req.GetMaxSeconds(), Revision: req.GetRevision(), UserID: req.GetContext().GetUserId(),
	})
	if err != nil {
		return nil, mapRecordingRecoveryError(err)
	}
	return &pb.SetRecordingRecoveryResponse{Report: mapRecordingRecovery(report)}, nil
}

func mapRecordingRecoveryError(err error) error {
	switch {
	case errors.Is(err, schedule.ErrInvalidInput):
		return grpcshared.InvalidArgument(err)
	case errors.Is(err, portscommon.ErrNotFound):
		return status.Error(codes.NotFound, "recovery target not found")
	case errors.Is(err, portscommon.ErrConflict):
		return status.Error(codes.Aborted, "recovery target or policy changed")
	default:
		return status.Error(codes.Internal, "recording recovery request failed")
	}
}

func mapRecordingRecovery(report ports.RecoveryReport) *pb.RecordingRecoveryResponse {
	out := &pb.RecordingRecoveryResponse{
		Scope:               report.Scope,
		TargetId:            report.TargetID,
		TargetName:          report.TargetName,
		CondominiumId:       report.CondominiumID,
		DvrId:               report.DvrID,
		Mode:                report.Mode,
		MaxSeconds:          report.MaxSeconds,
		Revision:            report.Revision,
		EffectiveMode:       report.EffectiveMode,
		EffectiveSource:     report.EffectiveSource,
		EffectiveMaxSeconds: report.EffectiveMaxSeconds,
		RuntimeKnown:        report.RuntimeKnown,
		SchedulerLimit:      report.SchedulerLimit,
		SchedulerMaxSeconds: report.SchedulerMaxSeconds,
		Restricted:          report.Restricted,
		Allowed:             report.Allowed,
		ConversionEnabled:   report.ConversionEnabled,
		Queued:              report.Queued,
		Running:             report.Running,
		Attempts_24H:        report.Attempts24h,
		Recovered_24H:       report.Recovered24h,
		Failed_24H:          report.Failed24h,
		AvgSeconds_24H:      report.AvgSeconds24h,
		Available:           report.Available,
		CapacityVisible:     report.CapacityVisible,
	}
	if report.DvrID != 0 {
		out.DvrBusy = &report.DVRBusy
		out.StorageState = report.StorageState
		out.LastConclusiveState = report.LastConclusiveState
		out.RecoveryBlocked = &report.RecoveryBlocked
		if !report.StorageObservedAt.IsZero() {
			out.StorageObservedAt = timestamppb.New(report.StorageObservedAt)
		}
		if !report.LastConclusiveObservedAt.IsZero() {
			out.LastConclusiveObservedAt = timestamppb.New(report.LastConclusiveObservedAt)
		}
	}
	return out
}
