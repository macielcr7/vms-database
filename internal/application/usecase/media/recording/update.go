package recording

import (
	"context"
	"fmt"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

type UpdateInput struct {
	RecordingID uint64
	Patch       portsmedia.RecordingUpdatePatch
}

type UpdateUseCase struct {
	Repo portsmedia.RecordingRepository
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (bool, error) {
	if uc.Repo == nil {
		return false, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if in.RecordingID == 0 {
		return false, fmt.Errorf("%w: recording_id is required", ErrInvalidInput)
	}

	dp := domainmedia.RecordingUpdatePatch{
		FileSize:                     in.Patch.FileSize,
		SourceFrameRate:              in.Patch.SourceFrameRate,
		CapturedDurationMS:           in.Patch.CapturedDurationMS,
		DurationSeconds:              in.Patch.DurationSeconds,
		Status:                       in.Patch.Status,
		StatusMessage:                in.Patch.StatusMessage,
		ReplacementRecordingID:       in.Patch.ReplacementRecordingID,
		RootRecordingID:              in.Patch.RootRecordingID,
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

	return uc.Repo.Update(ctx, in.RecordingID, portsmedia.RecordingUpdatePatch{
		FileSize:                     dp.FileSize,
		SourceFrameRate:              dp.SourceFrameRate,
		CapturedDurationMS:           dp.CapturedDurationMS,
		DurationSeconds:              dp.DurationSeconds,
		Status:                       dp.Status,
		StatusMessage:                dp.StatusMessage,
		ReplacementRecordingID:       dp.ReplacementRecordingID,
		RootRecordingID:              dp.RootRecordingID,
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
