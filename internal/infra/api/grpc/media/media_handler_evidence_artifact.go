package media

import (
	"context"
	"errors"

	usecaseevidenceartifact "github.com/macielcr7/vms-database/internal/application/usecase/media/evidence_artifact"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) CreateEvidenceArtifact(ctx context.Context, req *mediapb.CreateEvidenceArtifactRequest) (*mediapb.CreateEvidenceArtifactResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	item, err := h.ucCreateEvidence.Execute(ctx, usecaseevidenceartifact.CreateInput{
		Kind:              req.GetKind(),
		AssetKind:         req.GetAssetKind(),
		AssetID:           req.GetAssetId(),
		DvrID:             req.GetDvrId(),
		CameraID:          req.GetCameraId(),
		UserID:            req.GetUserId(),
		Status:            req.GetStatus(),
		StatusMessage:     req.GetStatusMessage(),
		FileName:          req.GetFileName(),
		FilePath:          req.GetFilePath(),
		ContentType:       req.GetContentType(),
		FileSize:          req.GetFileSize(),
		SnapshotAtSeconds: req.GetSnapshotAtSeconds(),
		ClipStartSeconds:  req.GetClipStartSeconds(),
		ClipEndSeconds:    req.GetClipEndSeconds(),
	})
	if err != nil {
		if errors.Is(err, usecaseevidenceartifact.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.CreateEvidenceArtifactResponse{Artifact: mapMediaEvidenceArtifact(item)}, nil
}
