package catalog

import (
	"context"

	"github.com/macielcr7/vms-database/internal/domain/entity/catalog"
)

// HealthPage limits a stable, ascending ID scan to a single request scope.
type HealthPage struct {
	AfterID       uint64
	Limit         int
	CondominiumID uint64
}

// DvrHealthPageRepository supplies credential-free DVRs in ascending ID order.
type DvrHealthPageRepository interface {
	ListActiveHealthPage(context.Context, HealthPage) ([]catalog.Dvr, error)
}

// CameraHealthPageRepository scans cameras belonging to several DVRs by camera ID.
type CameraHealthPageRepository interface {
	ListHealthPage(context.Context, []uint64, HealthPage) ([]catalog.Camera, error)
}
