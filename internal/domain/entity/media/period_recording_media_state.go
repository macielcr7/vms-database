package media

import "strings"

// MediaState describes the safest current interpretation of a period recording's replay media.
type MediaState string

const (
	MediaStateNotStarted       MediaState = "not_started"
	MediaStatePending          MediaState = "pending"
	MediaStateDownloading      MediaState = "downloading"
	MediaStateConverting       MediaState = "converting"
	MediaStateAvailable        MediaState = "available"
	MediaStateCaptureFailed    MediaState = "capture_failed"
	MediaStateConversionFailed MediaState = "conversion_failed"
	MediaStateRemoved          MediaState = "removed"
	MediaStateReview           MediaState = "review"
	MediaStateUnknown          MediaState = "unknown"
	MediaStateBlocked          MediaState = "blocked"
)

const automaticRecoveryStorageUnavailable = "automatic_recovery_storage_unavailable"

// PeriodRecordingMediaEvidence contains the replay details needed to derive a safe media state.
// Infrastructure code supplies this projection from the same database read as the period.
type PeriodRecordingMediaEvidence struct {
	Found                    bool
	DvrID                    uint64
	CameraID                 uint64
	Status                   string
	ConversionStatus         string
	MP4FilePath              string
	MP4FileSize              int64
	MP4DurationSeconds       float64
	ConversionError          string
	OriginalDeleted          bool
	CaptureGeneration        uint64
	PeriodRunUnstartedForID  uint64
	HasOpenMediaStorageAlert bool
}

// DerivePeriodRecordingMediaState returns a conservative media state without changing request status.
func DerivePeriodRecordingMediaState(period PeriodRecording, replay PeriodRecordingMediaEvidence) MediaState {
	periodStatus := strings.ToLower(strings.TrimSpace(period.Status))
	statusMessage := strings.TrimSpace(period.StatusMessage)

	if period.ReplaySessionID == 0 {
		if periodStatus == "failed" && statusMessage == automaticRecoveryStorageUnavailable {
			return MediaStateBlocked
		}
		if periodStatus == "processing" || periodStatus == "completed" ||
			statusMessage == "replay_started" || statusMessage == "replay_failed" ||
			strings.HasPrefix(statusMessage, "engine_attempt_uncertain:") {
			return MediaStateReview
		}
		return MediaStateNotStarted
	}

	// The repository only attaches matching DVR/camera rows. Treat a broken or
	// legacy reference as uncertain rather than trusting another device's media.
	if !replay.Found || replay.DvrID != period.DvrID || replay.CameraID != period.CameraID {
		return MediaStateReview
	}

	replayStatus := strings.ToLower(strings.TrimSpace(replay.Status))
	conversionStatus := strings.ToLower(strings.TrimSpace(replay.ConversionStatus))
	conversionError := strings.TrimSpace(replay.ConversionError)
	if periodStatus == "failed" && statusMessage == automaticRecoveryStorageUnavailable &&
		replayStatus == "failed" && conversionError == automaticRecoveryStorageUnavailable &&
		replay.PeriodRunUnstartedForID == period.ID && replay.CaptureGeneration == 0 {
		return MediaStateBlocked
	}
	if replay.HasOpenMediaStorageAlert {
		return MediaStateReview
	}

	switch replayStatus {
	case "pending":
		if replay.PeriodRunUnstartedForID == period.ID && replay.CaptureGeneration == 0 {
			return MediaStatePending
		}
		return MediaStateReview
	case "downloading":
		return MediaStateDownloading
	case "failed":
		return MediaStateCaptureFailed
	case "completed":
		switch conversionStatus {
		case "pending", "queued":
			return MediaStatePending
		case "converting":
			return MediaStateConverting
		case "failed":
			return MediaStateConversionFailed
		case "completed":
			if strings.TrimSpace(replay.MP4FilePath) != "" && replay.MP4FileSize > 0 && replay.MP4DurationSeconds > 0 {
				return MediaStateAvailable
			}
			if replay.OriginalDeleted {
				return MediaStateRemoved
			}
			return MediaStateReview
		default:
			return MediaStateUnknown
		}
	default:
		return MediaStateUnknown
	}
}
