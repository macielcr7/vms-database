package media

import (
	"context"
	"errors"
	"strings"

	usecaseevidenceartifact "github.com/macielcr7/vms-database/internal/application/usecase/media/evidence_artifact"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) GetEvidenceArtifact(ctx context.Context, req *mediapb.GetEvidenceArtifactRequest) (*mediapb.GetEvidenceArtifactResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucGetEvidence.Execute(ctx, usecaseevidenceartifact.GetInput{
		Kind: strings.ToLower(strings.TrimSpace(req.GetKind())),
		ID:   req.GetId(),
	})
	if err != nil {
		if errors.Is(err, usecaseevidenceartifact.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "evidence artifact not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &mediapb.GetEvidenceArtifactResponse{
		Artifact: mapMediaEvidenceArtifact(out),
	}, nil
}
