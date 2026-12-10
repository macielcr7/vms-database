package media

import (
	"context"
	"errors"
	"strings"

	usecaseevidenceartifact "github.com/macielcr7/vms-database/internal/application/usecase/media/evidence_artifact"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (h *MediaHandler) ListEvidenceArtifacts(ctx context.Context, req *mediapb.ListEvidenceArtifactsRequest) (*mediapb.ListEvidenceArtifactsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucListEvidence.Execute(ctx, usecaseevidenceartifact.ListInput{
		Filter: portsmedia.EvidenceArtifactListFilter{
			Kind:      strings.ToLower(strings.TrimSpace(req.GetKind())),
			AssetKind: strings.ToLower(strings.TrimSpace(req.GetAssetKind())),
			DvrID:     req.GetDvrId(),
			CameraID:  req.GetCameraId(),
			UserID:    req.GetUserId(),
			Status:    strings.ToLower(strings.TrimSpace(req.GetStatus())),
			Query:     strings.TrimSpace(req.GetQuery()),
		},
		Pagination: portscommon.Pagination{
			Page:    int(req.GetPage()),
			PerPage: int(req.GetPerPage()),
			Sort:    strings.TrimSpace(req.GetSort()),
			Order:   strings.TrimSpace(req.GetOrder()),
			Query:   strings.TrimSpace(req.GetQuery()),
		},
	})
	if err != nil {
		if errors.Is(err, usecaseevidenceartifact.ErrInvalidInput) {
			return nil, grpcshared.InvalidArgument(err)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	items := make([]*mediapb.EvidenceArtifact, 0, len(out.Items))
	for _, item := range out.Items {
		items = append(items, mapMediaEvidenceArtifact(item))
	}

	page := req.GetPage()
	if page == 0 {
		page = 1
	}
	perPage := req.GetPerPage()
	if perPage == 0 {
		perPage = 20
	}

	return &mediapb.ListEvidenceArtifactsResponse{
		Items:   items,
		Page:    page,
		PerPage: perPage,
		Total:   out.Total,
	}, nil
}
