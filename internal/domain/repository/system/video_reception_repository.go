package system

import (
	"context"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

// ReceptionWriter commits a batch with its per-session transitions.
type ReceptionWriter interface {
	ReportVideoReception(context.Context, uint64, uint64, []domain.ReceptionSample) (domain.ReceptionResult, error)
}

// ReceptionReader returns per-profile totals for a camera in scope.
type ReceptionReader interface {
	ListVideoReception(context.Context, uint64, uint64, uint32) (domain.ReceptionHistory, error)
}
