package media

import (
	"context"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// WithMediaMaintenance configures the internal maintenance operations.
func (h *MediaHandler) WithMediaMaintenance(repo portsmedia.MediaMaintenanceRepository) *MediaHandler {
	h.maintenance = repo
	return h
}

func (h *MediaHandler) ListConversionReconcileCandidates(ctx context.Context, req *mediapb.ListConversionReconcileCandidatesRequest) (*mediapb.ListConversionReconcileCandidatesResponse, error) {
	kind, err := h.maintenanceKind(req.GetKind())
	if err != nil {
		return nil, err
	}
	limit, err := maintenanceLimit(req.GetLimit())
	if err != nil {
		return nil, err
	}
	page, err := h.maintenance.ListConversionReconcileCandidates(ctx, kind, portsmedia.ConversionReconcileOptions{
		IncludePending:          req.GetIncludePending(),
		IncludeCompletedCleanup: req.GetIncludeCompletedCleanup(),
	}, req.GetAfterId(), limit)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*mediapb.ConversionReconcileCandidate, 0, len(page.Items))
	for _, item := range page.Items {
		out = append(out, &mediapb.ConversionReconcileCandidate{
			Observation: &mediapb.ConversionReconcileObservation{
				MediaId:                  item.Observation.MediaID,
				ConversionStatus:         mapConversionStatusFromDB(item.Observation.Status),
				ConversionGeneration:     item.Observation.Generation,
				ConversionStartedAt:      grpcshared.ToTimestamp(item.Observation.StartedAt),
				ConversionLeaseExpiresAt: grpcshared.ToTimestamp(item.Observation.LeaseExpiresAt),
			},
			SourceFilePath:  item.SourceFilePath,
			TargetFilePath:  item.TargetFilePath,
			SourceFrameRate: item.SourceFrameRate,
		})
	}
	return &mediapb.ListConversionReconcileCandidatesResponse{Items: out, OldestBacklogAgeSeconds: page.OldestBacklogAgeSeconds}, nil
}

func (h *MediaHandler) PrepareConversionReconcile(ctx context.Context, req *mediapb.PrepareConversionReconcileRequest) (*mediapb.PrepareConversionReconcileResponse, error) {
	kind, err := h.maintenanceKind(req.GetKind())
	if err != nil {
		return nil, err
	}
	observed := req.GetObservation()
	if observed.GetMediaId() == 0 {
		return nil, status.Error(codes.InvalidArgument, "observation media_id is required")
	}
	observedStatus, err := mapConversionStatusToDB(observed.GetConversionStatus())
	if err != nil || (observedStatus != "pending" && observedStatus != "queued" && observedStatus != "converting" && observedStatus != "completed") {
		return nil, status.Error(codes.InvalidArgument, "observation conversion_status is invalid")
	}
	startedAt, expiresAt := observed.GetConversionStartedAt(), observed.GetConversionLeaseExpiresAt()
	if (startedAt != nil && !startedAt.IsValid()) || (expiresAt != nil && !expiresAt.IsValid()) {
		return nil, status.Error(codes.InvalidArgument, "observation timestamps are invalid")
	}
	generation, applied, err := h.maintenance.PrepareConversionReconcile(ctx, kind, portsmedia.ConversionObservation{
		MediaID:        observed.GetMediaId(),
		Status:         observedStatus,
		Generation:     observed.GetConversionGeneration(),
		StartedAt:      grpcshared.FromTimestamp(startedAt),
		LeaseExpiresAt: grpcshared.FromTimestamp(expiresAt),
	}, req.GetQueue())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.PrepareConversionReconcileResponse{Applied: applied, ConversionGeneration: generation}, nil
}

func (h *MediaHandler) ListRetentionCandidates(ctx context.Context, req *mediapb.ListRetentionCandidatesRequest) (*mediapb.ListRetentionCandidatesResponse, error) {
	kind, err := h.maintenanceKind(req.GetKind())
	if err != nil {
		return nil, err
	}
	limit, err := maintenanceLimit(req.GetLimit())
	if err != nil {
		return nil, err
	}
	if req.GetDefaultRetentionDays() == 0 {
		return nil, status.Error(codes.InvalidArgument, "default_retention_days is required")
	}
	page, err := h.maintenance.ListRetentionCandidates(ctx, kind, req.GetDefaultRetentionDays(), portsmedia.RetentionCursor{
		ReadyAtUnixSeconds: req.GetAfterReadyAtUnixSeconds(), MediaID: req.GetAfterId(),
	}, limit)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	out := make([]*mediapb.RetentionCandidate, 0, len(page.Items))
	for _, item := range page.Items {
		out = append(out, &mediapb.RetentionCandidate{
			MediaId:              item.MediaID,
			ConversionStatus:     mapConversionStatusFromDB(item.ConversionStatus),
			ConversionGeneration: item.ConversionGeneration,
			Attempt:              item.Attempt,
			ReadyAtUnixSeconds:   item.ReadyAtUnixSeconds,
		})
	}
	return &mediapb.ListRetentionCandidatesResponse{Items: out, OldestBacklogAgeSeconds: page.OldestBacklogAgeSeconds}, nil
}

func (h *MediaHandler) ReserveRetention(ctx context.Context, req *mediapb.ReserveRetentionRequest) (*mediapb.ReserveRetentionResponse, error) {
	kind, err := h.maintenanceKind(req.GetKind())
	if err != nil {
		return nil, err
	}
	candidate := req.GetCandidate()
	if candidate.GetMediaId() == 0 || req.GetDefaultRetentionDays() == 0 {
		return nil, status.Error(codes.InvalidArgument, "candidate media_id and default_retention_days are required")
	}
	observedStatus, err := mapConversionStatusToDB(candidate.GetConversionStatus())
	if err != nil || observedStatus == "" {
		return nil, status.Error(codes.InvalidArgument, "candidate conversion_status is invalid")
	}
	reserved, err := h.maintenance.ReserveRetention(ctx, kind, req.GetDefaultRetentionDays(), portsmedia.RetentionCandidate{
		MediaID:              candidate.GetMediaId(),
		ConversionStatus:     observedStatus,
		ConversionGeneration: candidate.GetConversionGeneration(),
		Attempt:              candidate.GetAttempt(),
	})
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if reserved.Attempt == 0 {
		return &mediapb.ReserveRetentionResponse{}, nil
	}
	return &mediapb.ReserveRetentionResponse{Reservation: &mediapb.RetentionReservation{
		Attempt:          reserved.Attempt,
		OriginalFilePath: reserved.OriginalFilePath,
		Mp4FilePath:      reserved.Mp4FilePath,
	}}, nil
}

func (h *MediaHandler) FinishRetention(ctx context.Context, req *mediapb.FinishRetentionRequest) (*mediapb.FinishRetentionResponse, error) {
	kind, err := h.maintenanceKind(req.GetKind())
	if err != nil {
		return nil, err
	}
	if req.GetMediaId() == 0 || req.GetAttempt() == 0 {
		return nil, status.Error(codes.InvalidArgument, "media_id and attempt are required")
	}
	deleted, err := h.maintenance.FinishRetention(ctx, kind, req.GetMediaId(), req.GetAttempt())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &mediapb.FinishRetentionResponse{Deleted: deleted}, nil
}

func (h *MediaHandler) maintenanceKind(kind mediapb.MaintenanceMediaKind) (portsmedia.MaintenanceKind, error) {
	if h.maintenance == nil {
		return "", status.Error(codes.Unavailable, "media maintenance repository is unavailable")
	}
	switch kind {
	case mediapb.MaintenanceMediaKind_MAINTENANCE_MEDIA_KIND_RECORDING:
		return portsmedia.MaintenanceRecording, nil
	case mediapb.MaintenanceMediaKind_MAINTENANCE_MEDIA_KIND_REPLAY:
		return portsmedia.MaintenanceReplay, nil
	default:
		return "", status.Error(codes.InvalidArgument, "kind is invalid")
	}
}

func maintenanceLimit(limit uint32) (uint32, error) {
	if limit > portsmedia.MaxMediaMaintenancePageSize {
		return 0, status.Errorf(codes.InvalidArgument, "limit exceeds %d", portsmedia.MaxMediaMaintenancePageSize)
	}
	if limit == 0 {
		return 100, nil
	}
	return limit, nil
}
