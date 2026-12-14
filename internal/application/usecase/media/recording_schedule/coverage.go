package recording_schedule

import (
	"context"
	"time"

	ports "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CoverageUseCase struct{ Repo ports.CoverageRepository }

const maxCoveragePageSize = 500

func (u CoverageUseCase) Execute(ctx context.Context, f ports.CoverageFilter) (ports.CoverageReport, error) {
	if f.From.IsZero() || !f.To.After(f.From) || f.To.Sub(f.From) > 31*24*time.Hour {
		return ports.CoverageReport{}, ErrInvalidInput
	}
	if f.PageSize > maxCoveragePageSize || (f.After != nil && (f.PageSize == 0 || f.After.ScheduleID == 0 ||
		f.After.Start.Before(f.From) || !f.After.Start.Before(f.To))) {
		return ports.CoverageReport{}, ErrInvalidInput
	}
	return u.Repo.ListCoverage(ctx, f)
}
