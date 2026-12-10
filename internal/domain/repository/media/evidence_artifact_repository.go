package media

import (
	"context"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type EvidenceArtifactCreateParams struct {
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

type EvidenceArtifactListFilter struct {
	Kind      string
	AssetKind string
	DvrID     uint64
	CameraID  uint64
	UserID    uint64
	Status    string
	Query     string
}

type EvidenceArtifactRepository interface {
	Create(ctx context.Context, p EvidenceArtifactCreateParams) (domainmedia.EvidenceArtifact, error)
	Get(ctx context.Context, kind string, id uint64) (domainmedia.EvidenceArtifact, error)
	List(ctx context.Context, filter EvidenceArtifactListFilter, p portscommon.Pagination) ([]domainmedia.EvidenceArtifact, uint64, error)
}
