package evidence_artifact

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	Kind              string
	AssetKind         string
	AssetID           uint64
	DvrID             uint64
	CameraID          uint64
	UserID            uint64
	Status            string
	StatusMessage     string
	FileName          string
	FilePath          string
	ContentType       string
	FileSize          uint64
	SnapshotAtSeconds float64
	ClipStartSeconds  float64
	ClipEndSeconds    float64
}

type CreateUseCase struct {
	Repo portsmedia.EvidenceArtifactRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.EvidenceArtifact, error) {
	if uc.Repo == nil {
		return domainmedia.EvidenceArtifact{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	params, err := domainmedia.NewEvidenceArtifactCreateParams(domainmedia.EvidenceArtifactCreateParams{
		Kind:              in.Kind,
		AssetKind:         in.AssetKind,
		AssetID:           in.AssetID,
		DvrID:             in.DvrID,
		CameraID:          in.CameraID,
		UserID:            in.UserID,
		Status:            in.Status,
		StatusMessage:     in.StatusMessage,
		FileName:          in.FileName,
		FilePath:          in.FilePath,
		ContentType:       in.ContentType,
		FileSize:          in.FileSize,
		SnapshotAtSeconds: in.SnapshotAtSeconds,
		ClipStartSeconds:  in.ClipStartSeconds,
		ClipEndSeconds:    in.ClipEndSeconds,
	})
	if err != nil {
		return domainmedia.EvidenceArtifact{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Create(ctx, portsmedia.EvidenceArtifactCreateParams{
		Kind:              params.Kind,
		AssetKind:         params.AssetKind,
		AssetID:           params.AssetID,
		DvrID:             params.DvrID,
		CameraID:          params.CameraID,
		UserID:            params.UserID,
		Status:            params.Status,
		StatusMessage:     params.StatusMessage,
		FileName:          params.FileName,
		FilePath:          params.FilePath,
		ContentType:       params.ContentType,
		FileSize:          params.FileSize,
		SnapshotAtSeconds: params.SnapshotAtSeconds,
		ClipStartSeconds:  params.ClipStartSeconds,
		ClipEndSeconds:    params.ClipEndSeconds,
	})
}
