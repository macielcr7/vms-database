package media

import (
	"fmt"
	"strings"

	"github.com/macielcr7/vms-database/internal/domain/entity/media"
	grpcshared "github.com/macielcr7/vms-database/internal/infra/api/grpc/shared"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	mediapb "github.com/macielcr7/vms-proto-go/gen/database/media"
)

func mapMediaRecording(r media.Recording) *mediapb.Recording {
	out := &mediapb.Recording{
		Id:                     r.ID,
		DvrId:                  r.DvrID,
		CameraId:               r.CameraID,
		UserId:                 r.UserID,
		FileName:               r.FileName,
		FilePath:               r.FilePath,
		FileSize:               r.FileSize,
		DurationSeconds:        r.DurationSeconds,
		StartTime:              grpcshared.ToTimestamp(r.StartTime),
		EndTime:                grpcshared.ToTimestamp(r.EndTime),
		RecordingType:          mapRecordingTypeFromDB(r.RecordingType),
		Status:                 mapRecordingStatusFromDB(r.Status),
		StatusMessage:          r.StatusMessage,
		ReplacementRecordingId: r.ReplacementRecordingID,
		RootRecordingId:        r.RootRecordingID,
		ContinuationGeneration: r.ContinuationGeneration,
		ConversionStatus:       mapConversionStatusFromDB(r.ConversionStatus),
		ConversionGeneration:   r.ConversionGeneration,
		SourceFrameRate:        r.SourceFrameRate,
		CapturedDurationMs:     r.CapturedDurationMS,
		Mp4FileName:            r.Mp4FileName,
		Mp4FilePath:            r.Mp4FilePath,
		Mp4FileSize:            r.Mp4FileSize,
		Mp4DurationSeconds:     r.Mp4DurationSeconds,
		RetentionDays:          r.RetentionDays,
	}
	if !r.ConversionStartedAt.IsZero() {
		out.ConversionStartedAt = grpcshared.ToTimestamp(r.ConversionStartedAt)
	}
	out.OriginalDeleted = r.OriginalDeleted
	return out
}

func mapMediaReplaySession(r media.ReplaySession) *mediapb.ReplaySession {
	out := &mediapb.ReplaySession{
		Id:                   r.ID,
		DvrId:                r.DvrID,
		CameraId:             r.CameraID,
		UserId:               r.UserID,
		StartTime:            grpcshared.ToTimestamp(r.StartTime),
		EndTime:              grpcshared.ToTimestamp(r.EndTime),
		Status:               mapReplayStatusFromDB(r.Status),
		FileName:             r.FileName,
		FilePath:             r.FilePath,
		FileSize:             r.FileSize,
		ConversionStatus:     mapConversionStatusFromDB(r.ConversionStatus),
		ConversionGeneration: r.ConversionGeneration,
		CaptureGeneration:    r.CaptureGeneration,
		SourceFrameRate:      r.SourceFrameRate,
		Mp4FileName:          r.Mp4FileName,
		Mp4FilePath:          r.Mp4FilePath,
		Mp4FileSize:          r.Mp4FileSize,
		Mp4DurationSeconds:   r.Mp4DurationSeconds,
	}
	if !r.ConversionStartedAt.IsZero() {
		out.ConversionStartedAt = grpcshared.ToTimestamp(r.ConversionStartedAt)
	}
	out.OriginalDeleted = r.OriginalDeleted
	return out
}

func mapMediaPeriodRecording(r media.PeriodRecording) *mediapb.PeriodRecording {
	out := &mediapb.PeriodRecording{
		Id:              r.ID,
		DvrId:           r.DvrID,
		CameraId:        r.CameraID,
		UserId:          r.UserID,
		StartTime:       grpcshared.ToTimestamp(r.StartTime),
		EndTime:         grpcshared.ToTimestamp(r.EndTime),
		ReleaseAt:       grpcshared.ToTimestamp(r.ReleaseAt),
		Status:          mapPeriodRecordingStatusFromDB(r.Status),
		StatusMessage:   r.StatusMessage,
		ReplaySessionId: r.ReplaySessionID,
		MediaState:      string(r.MediaState),
	}
	if !r.CreatedAt.IsZero() {
		out.CreatedAt = grpcshared.ToTimestamp(r.CreatedAt)
	}
	if !r.UpdatedAt.IsZero() {
		out.UpdatedAt = grpcshared.ToTimestamp(r.UpdatedAt)
	}
	return out
}

func mapMediaLiveStreamSession(s media.LiveStreamSession) *mediapb.LiveStreamSession {
	out := &mediapb.LiveStreamSession{
		SessionId: s.ID,
		DvrId:     s.DvrID,
		CameraId:  s.CameraID,
		UserId:    s.UserID,
		StreamId:  s.StreamID,
		ExpiresAt: grpcshared.ToTimestamp(s.ExpiresAt),
		CreatedAt: grpcshared.ToTimestamp(s.CreatedAt),
		UpdatedAt: grpcshared.ToTimestamp(s.UpdatedAt),
	}
	out.RequestedStreamType = grpcshared.MapStreamTypeFromDB(s.RequestedStreamType)
	out.EffectiveStreamType = grpcshared.MapStreamTypeFromDB(s.EffectiveStreamType)
	out.StreamSwitchReason = s.StreamSwitchReason
	if !s.StreamSwitchedAt.IsZero() {
		out.StreamSwitchedAt = grpcshared.ToTimestamp(s.StreamSwitchedAt)
	}
	return out
}

func mapMediaLiveWallLayout(item media.LiveWallLayout) *mediapb.LiveWallLayout {
	out := &mediapb.LiveWallLayout{
		Id:             item.ID,
		Name:           item.Name,
		OwnerUserId:    item.OwnerUserID,
		DvrId:          item.DvrID,
		GridPreset:     string(item.GridPreset),
		CameraIds:      append([]uint64(nil), item.CameraIDs...),
		SharedWithRole: item.SharedWithRole,
		CreatedAt:      grpcshared.ToTimestamp(item.CreatedAt),
		UpdatedAt:      grpcshared.ToTimestamp(item.UpdatedAt),
	}
	if item.SharedWithRole && item.SharedRoleID != 0 {
		out.SharedRoleId = &item.SharedRoleID
	}
	return out
}

func mapMediaRecordingSchedule(s media.RecordingSchedule) *mediapb.RecordingSchedule {
	out := &mediapb.RecordingSchedule{
		RunsTruncated: s.RunsTruncated,
		Id:            s.ID,
		DvrId:         s.DvrID,
		CameraId:      s.CameraID,
		UserId:        s.UserID,
		ScheduleName:  s.ScheduleName,
		Enabled:       s.Enabled,
		StartTime:     s.StartTime,
		EndTime:       s.EndTime,
		DaysOfWeek:    append([]uint32(nil), s.DaysOfWeek...),
		Status:        s.Status,
	}
	for _, run := range s.Runs {
		item := &mediapb.RecordingScheduleRun{ScheduledStart: grpcshared.ToTimestamp(run.ScheduledStart)}
		if run.RecordingID != 0 {
			item.RecordingId = &run.RecordingID
		}
		if run.Outcome != "" {
			item.Outcome = &run.Outcome
		}
		if run.OutcomeReason != "" {
			item.OutcomeReason = &run.OutcomeReason
		}
		out.Runs = append(out.Runs, item)
	}
	if s.ProfileID != 0 {
		out.EffectiveProfileId = &s.ProfileID
	}
	if s.RetentionDays != 0 {
		out.EffectiveRetentionDays = &s.RetentionDays
	}
	if !s.LastRunTime.IsZero() {
		out.LastRunTime = grpcshared.ToTimestamp(s.LastRunTime)
	}
	if !s.NextRunTime.IsZero() {
		out.NextRunTime = grpcshared.ToTimestamp(s.NextRunTime)
	}
	if !s.CreatedAt.IsZero() {
		out.CreatedAt = grpcshared.ToTimestamp(s.CreatedAt)
	}
	if !s.UpdatedAt.IsZero() {
		out.UpdatedAt = grpcshared.ToTimestamp(s.UpdatedAt)
	}
	return out
}

func mapMediaRecordingPolicy(item media.RecordingPolicy) *mediapb.RecordingPolicy {
	out := &mediapb.RecordingPolicy{
		Id:              item.ID,
		Name:            item.Name,
		Description:     item.Description,
		Enabled:         item.Enabled,
		Status:          item.Status,
		RetentionDays:   item.RetentionDays,
		StartTime:       item.StartTime,
		EndTime:         item.EndTime,
		DaysOfWeek:      append([]uint32(nil), item.DaysOfWeek...),
		CreatedByUserId: item.CreatedBy,
		UpdatedByUserId: item.UpdatedBy,
	}
	if !item.CreatedAt.IsZero() {
		out.CreatedAt = grpcshared.ToTimestamp(item.CreatedAt)
	}
	if !item.UpdatedAt.IsZero() {
		out.UpdatedAt = grpcshared.ToTimestamp(item.UpdatedAt)
	}
	return out
}

func mapMediaRecordingPolicyBinding(item media.RecordingPolicyBinding) *mediapb.RecordingPolicyBinding {
	out := &mediapb.RecordingPolicyBinding{
		Id:                item.ID,
		ScopeKind:         item.ScopeKind,
		ScopeId:           item.ScopeID,
		RecordingPolicyId: item.RecordingPolicyID,
		RetentionDays:     item.RetentionDays,
		CreatedByUserId:   item.CreatedBy,
		UpdatedByUserId:   item.UpdatedBy,
	}
	if !item.CreatedAt.IsZero() {
		out.CreatedAt = grpcshared.ToTimestamp(item.CreatedAt)
	}
	if !item.UpdatedAt.IsZero() {
		out.UpdatedAt = grpcshared.ToTimestamp(item.UpdatedAt)
	}
	return out
}

func mapMediaEvidenceArtifact(item media.EvidenceArtifact) *mediapb.EvidenceArtifact {
	out := &mediapb.EvidenceArtifact{
		Id:                item.ID,
		Kind:              item.Kind,
		AssetKind:         item.AssetKind,
		AssetId:           item.AssetID,
		DvrId:             item.DvrID,
		CameraId:          item.CameraID,
		UserId:            item.UserID,
		Status:            item.Status,
		StatusMessage:     item.StatusMessage,
		FileName:          item.FileName,
		FilePath:          item.FilePath,
		ContentType:       item.ContentType,
		FileSize:          item.FileSize,
		SnapshotAtSeconds: item.SnapshotAtSeconds,
		ClipStartSeconds:  item.ClipStartSeconds,
		ClipEndSeconds:    item.ClipEndSeconds,
	}
	if !item.CreatedAt.IsZero() {
		out.CreatedAt = grpcshared.ToTimestamp(item.CreatedAt)
	}
	if !item.UpdatedAt.IsZero() {
		out.UpdatedAt = grpcshared.ToTimestamp(item.UpdatedAt)
	}
	return out
}

func mapRecordingTypeFromDB(s string) commonpb.RecordingType {
	switch strings.ToLower(s) {
	case "manual":
		return commonpb.RecordingType_RECORDING_TYPE_MANUAL
	case "motion":
		return commonpb.RecordingType_RECORDING_TYPE_MOTION
	case "scheduled":
		return commonpb.RecordingType_RECORDING_TYPE_SCHEDULED
	default:
		return commonpb.RecordingType_RECORDING_TYPE_UNSPECIFIED
	}
}

func mapRecordingTypeToDB(s commonpb.RecordingType) (string, error) {
	switch s {
	case commonpb.RecordingType_RECORDING_TYPE_UNSPECIFIED:
		return "", nil
	case commonpb.RecordingType_RECORDING_TYPE_MANUAL:
		return "manual", nil
	case commonpb.RecordingType_RECORDING_TYPE_MOTION:
		return "motion", nil
	case commonpb.RecordingType_RECORDING_TYPE_SCHEDULED:
		return "scheduled", nil
	default:
		return "", fmt.Errorf("invalid RecordingType: %v", s)
	}
}

func mapRecordingStatusFromDB(s string) commonpb.RecordingStatus {
	switch strings.ToLower(s) {
	case "pending":
		return commonpb.RecordingStatus_RECORDING_STATUS_PENDING
	case "processing":
		return commonpb.RecordingStatus_RECORDING_STATUS_PROCESSING
	case "completed":
		return commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED
	case "failed":
		return commonpb.RecordingStatus_RECORDING_STATUS_FAILED
	default:
		return commonpb.RecordingStatus_RECORDING_STATUS_UNSPECIFIED
	}
}

func mapRecordingStatusToDB(s commonpb.RecordingStatus) (string, error) {
	switch s {
	case commonpb.RecordingStatus_RECORDING_STATUS_UNSPECIFIED:
		return "", nil
	case commonpb.RecordingStatus_RECORDING_STATUS_PENDING:
		return "pending", nil
	case commonpb.RecordingStatus_RECORDING_STATUS_PROCESSING:
		return "processing", nil
	case commonpb.RecordingStatus_RECORDING_STATUS_COMPLETED:
		return "completed", nil
	case commonpb.RecordingStatus_RECORDING_STATUS_FAILED:
		return "failed", nil
	default:
		return "", fmt.Errorf("invalid RecordingStatus: %v", s)
	}
}

func mapReplayStatusFromDB(s string) commonpb.ReplayStatus {
	switch strings.ToLower(s) {
	case "pending":
		return commonpb.ReplayStatus_REPLAY_STATUS_PENDING
	case "downloading":
		return commonpb.ReplayStatus_REPLAY_STATUS_DOWNLOADING
	case "completed":
		return commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED
	case "failed":
		return commonpb.ReplayStatus_REPLAY_STATUS_FAILED
	default:
		return commonpb.ReplayStatus_REPLAY_STATUS_UNSPECIFIED
	}
}

func mapReplayStatusToDB(s commonpb.ReplayStatus) (string, error) {
	switch s {
	case commonpb.ReplayStatus_REPLAY_STATUS_UNSPECIFIED:
		return "", nil
	case commonpb.ReplayStatus_REPLAY_STATUS_PENDING:
		return "pending", nil
	case commonpb.ReplayStatus_REPLAY_STATUS_DOWNLOADING:
		return "downloading", nil
	case commonpb.ReplayStatus_REPLAY_STATUS_COMPLETED:
		return "completed", nil
	case commonpb.ReplayStatus_REPLAY_STATUS_FAILED:
		return "failed", nil
	default:
		return "", fmt.Errorf("invalid ReplayStatus: %v", s)
	}
}

func mapPeriodRecordingStatusFromDB(s string) mediapb.PeriodRecordingStatus {
	switch strings.ToLower(s) {
	case "pending":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PENDING
	case "scheduled":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_SCHEDULED
	case "processing":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PROCESSING
	case "completed":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_COMPLETED
	case "failed":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_FAILED
	case "canceled":
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_CANCELED
	default:
		return mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_UNSPECIFIED
	}
}

func mapPeriodRecordingStatusToDB(s mediapb.PeriodRecordingStatus) (string, error) {
	switch s {
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_UNSPECIFIED:
		return "", nil
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PENDING:
		return "pending", nil
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_SCHEDULED:
		return "scheduled", nil
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_PROCESSING:
		return "processing", nil
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_COMPLETED:
		return "completed", nil
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_FAILED:
		return "failed", nil
	case mediapb.PeriodRecordingStatus_PERIOD_RECORDING_STATUS_CANCELED:
		return "canceled", nil
	default:
		return "", fmt.Errorf("invalid PeriodRecordingStatus: %v", s)
	}
}

func mapConversionStatusFromDB(s string) commonpb.ConversionStatus {
	switch strings.ToLower(s) {
	case "pending":
		return commonpb.ConversionStatus_CONVERSION_STATUS_PENDING
	case "queued":
		return commonpb.ConversionStatus_CONVERSION_STATUS_QUEUED
	case "converting":
		return commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING
	case "completed":
		return commonpb.ConversionStatus_CONVERSION_STATUS_COMPLETED
	case "failed":
		return commonpb.ConversionStatus_CONVERSION_STATUS_FAILED
	case "skipped":
		return commonpb.ConversionStatus_CONVERSION_STATUS_SKIPPED
	default:
		return commonpb.ConversionStatus_CONVERSION_STATUS_UNSPECIFIED
	}
}

func mapConversionStatusToDB(s commonpb.ConversionStatus) (string, error) {
	switch s {
	case commonpb.ConversionStatus_CONVERSION_STATUS_UNSPECIFIED:
		return "", nil
	case commonpb.ConversionStatus_CONVERSION_STATUS_PENDING:
		return "pending", nil
	case commonpb.ConversionStatus_CONVERSION_STATUS_QUEUED:
		return "queued", nil
	case commonpb.ConversionStatus_CONVERSION_STATUS_CONVERTING:
		return "converting", nil
	case commonpb.ConversionStatus_CONVERSION_STATUS_COMPLETED:
		return "completed", nil
	case commonpb.ConversionStatus_CONVERSION_STATUS_FAILED:
		return "failed", nil
	case commonpb.ConversionStatus_CONVERSION_STATUS_SKIPPED:
		return "skipped", nil
	default:
		return "", fmt.Errorf("invalid ConversionStatus: %v", s)
	}
}

func mapRecordingStatusesToDB(items []commonpb.RecordingStatus) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		value, err := mapRecordingStatusToDB(item)
		if err != nil || value == "" {
			continue
		}
		out = append(out, value)
	}
	return out
}

func mapReplayStatusesToDB(items []commonpb.ReplayStatus) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		value, err := mapReplayStatusToDB(item)
		if err != nil || value == "" {
			continue
		}
		out = append(out, value)
	}
	return out
}

func mapConversionStatusesToDB(items []commonpb.ConversionStatus) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		value, err := mapConversionStatusToDB(item)
		if err != nil || value == "" {
			continue
		}
		out = append(out, value)
	}
	return out
}
