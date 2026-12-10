package catalog

import (
	"context"

	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type CameraListFilter struct {
	DvrID          uint64
	CondominiumID  uint64
	Status         string
	Channel        *int
	Query          string
}

type CameraCreateParams struct {
	DvrID                   uint64
	Channel                 int
	Name                    string
	Description             string
	Model                   string
	StreamType              string
	Status                  string
	RecordingEnabled        bool
	StreamingEnabled        bool
	ContinuousStreamEnabled bool
}

type CameraUpdatePatch struct {
	DvrID                   *uint64
	Channel                 *int
	Name                    *string
	Description             *string
	Model                   *string
	StreamType              *string
	Status                  *string
	RecordingEnabled        *bool
	StreamingEnabled        *bool
	ContinuousStreamEnabled *bool
}

type CameraReadRepository interface {
	Get(ctx context.Context, cameraID uint64) (domaincatalog.Camera, error)
	ListByDvr(ctx context.Context, dvrID uint64) ([]domaincatalog.Camera, error)
	List(ctx context.Context, filter CameraListFilter, p portscommon.Pagination) ([]domaincatalog.Camera, uint64, error)
}

type CameraWriteRepository interface {
	Create(ctx context.Context, p CameraCreateParams) (domaincatalog.Camera, error)
	Update(ctx context.Context, cameraID uint64, patch CameraUpdatePatch) (domaincatalog.Camera, error)
	Delete(ctx context.Context, cameraID uint64) (bool, error)
}

type CameraRepository interface {
	CameraReadRepository
	CameraWriteRepository
}
