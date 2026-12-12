package replay

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateInput struct {
	ReplaySessionID uint64
	Patch           portsmedia.ReplaySessionUpdatePatch
}

type UpdateUseCase struct {
	Repo portsmedia.ReplaySessionRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.ReplaySessionID == 0 {
		return false, fmt.Errorf("%w: replay_session_id is required", ErrInvalidInput)
	}

	dp := domainmedia.ReplaySessionUpdatePatch{
		FileSize:                     in.Patch.FileSize,
		SourceFrameRate:              in.Patch.SourceFrameRate,
		Status:                       in.Patch.Status,
		ConversionStatus:             in.Patch.ConversionStatus,
		ExpectedConversionStatus:     in.Patch.ExpectedConversionStatus,
		ExpectedConversionGeneration: in.Patch.ExpectedConversionGeneration,
		Mp4FileName:                  in.Patch.Mp4FileName,
		Mp4FilePath:                  in.Patch.Mp4FilePath,
		Mp4FileSize:                  in.Patch.Mp4FileSize,
		Mp4DurationSeconds:           in.Patch.Mp4DurationSeconds,
		ConversionStartedAt:          in.Patch.ConversionStartedAt,
		ExpectedConversionStartedAt:  in.Patch.ExpectedConversionStartedAt,
		ConversionCompletedAt:        in.Patch.ConversionCompletedAt,
		ConversionError:              in.Patch.ConversionError,
		OriginalDeleted:              in.Patch.OriginalDeleted,
	}
	dp.Normalize()
	if err := dp.Validate(); err != nil {
		return false, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	return uc.Repo.Update(ctx, in.ReplaySessionID, portsmedia.ReplaySessionUpdatePatch{
		FileSize:                     dp.FileSize,
		SourceFrameRate:              dp.SourceFrameRate,
		Status:                       dp.Status,
		ConversionStatus:             dp.ConversionStatus,
		ExpectedConversionStatus:     dp.ExpectedConversionStatus,
		ExpectedConversionGeneration: dp.ExpectedConversionGeneration,
		Mp4FileName:                  dp.Mp4FileName,
		Mp4FilePath:                  dp.Mp4FilePath,
		Mp4FileSize:                  dp.Mp4FileSize,
		Mp4DurationSeconds:           dp.Mp4DurationSeconds,
		ConversionStartedAt:          dp.ConversionStartedAt,
		ExpectedConversionStartedAt:  dp.ExpectedConversionStartedAt,
		ConversionCompletedAt:        dp.ConversionCompletedAt,
		ConversionError:              dp.ConversionError,
		OriginalDeleted:              dp.OriginalDeleted,
	})
}
