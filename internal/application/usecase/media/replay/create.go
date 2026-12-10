package replay

import (
	"context"
	"fmt"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type CreateInput struct {
	DvrID    uint64 `valid:"required"`
	CameraID uint64 `valid:"required"`

	UserID    uint64
	StartTime time.Time
	EndTime   time.Time
	FileName  string
	FilePath  string
}

type CreateUseCase struct {
	Repo portsmedia.ReplaySessionRepository
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainmedia.ReplaySession, error) {
	if uc.Repo == nil {
		return domainmedia.ReplaySession{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	start := in.StartTime
	if start.IsZero() {
		start = time.Now().UTC()
	}
	end := in.EndTime
	if end.IsZero() {
		end = start
	}

	p, err := domainmedia.NewReplaySessionCreate(domainmedia.ReplaySessionCreateParams{
		DvrID:     in.DvrID,
		CameraID:  in.CameraID,
		UserID:    in.UserID,
		StartTime: start,
		EndTime:   end,
		FileName:  in.FileName,
		FilePath:  in.FilePath,
	})
	if err != nil {
		return domainmedia.ReplaySession{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	return uc.Repo.Create(ctx, portsmedia.ReplaySessionCreateParams{
		DvrID:     p.DvrID,
		CameraID:  p.CameraID,
		UserID:    p.UserID,
		StartTime: p.StartTime,
		EndTime:   p.EndTime,
		FileName:  p.FileName,
		FilePath:  p.FilePath,
	})
}
