package media

import "testing"

func TestDerivePeriodRecordingMediaState(t *testing.T) {
	const periodID = 42
	period := PeriodRecording{ID: periodID, DvrID: 7, CameraID: 9, Status: "completed", ReplaySessionID: 13}
	matching := PeriodRecordingMediaEvidence{
		Found: true, DvrID: period.DvrID, CameraID: period.CameraID,
		Status: "completed", ConversionStatus: "completed",
		MP4FilePath: "replays/replay.mp4", MP4FileSize: 2048, MP4DurationSeconds: 60,
	}

	tests := []struct {
		name   string
		period PeriodRecording
		replay PeriodRecordingMediaEvidence
		want   MediaState
	}{
		{name: "not started", period: PeriodRecording{Status: "pending"}, want: MediaStateNotStarted},
		{
			name: "storage suspended before replay", period: PeriodRecording{ID: periodID, Status: "failed", StatusMessage: automaticRecoveryStorageUnavailable},
			want: MediaStateBlocked,
		},
		{name: "started period without a link needs review", period: PeriodRecording{Status: "completed", StatusMessage: "replay_started"}, want: MediaStateReview},
		{name: "missing linked replay needs review", period: period, want: MediaStateReview},
		{
			name: "wrong DVR is isolated", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.DvrID++; return e }(), want: MediaStateReview,
		},
		{
			name: "wrong camera is isolated", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.CameraID++; return e }(), want: MediaStateReview,
		},
		{
			name: "pending requires durable no-start proof", period: period,
			replay: func() PeriodRecordingMediaEvidence {
				e := matching
				e.Status = "pending"
				e.PeriodRunUnstartedForID = periodID
				return e
			}(),
			want: MediaStatePending,
		},
		{
			name: "unproven pending replay needs review", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.Status = "pending"; return e }(),
			want:   MediaStateReview,
		},
		{
			name: "downloading", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.Status = "downloading"; return e }(),
			want:   MediaStateDownloading,
		},
		{
			name: "capture failed", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.Status = "failed"; e.MP4FilePath = ""; return e }(),
			want:   MediaStateCaptureFailed,
		},
		{
			name: "conversion failed", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.ConversionStatus = "failed"; return e }(),
			want:   MediaStateConversionFailed,
		},
		{
			name: "converting", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.ConversionStatus = "converting"; return e }(),
			want:   MediaStateConverting,
		},
		{name: "available requires path size and duration", period: period, replay: matching, want: MediaStateAvailable},
		{
			name: "completed conversion without MP4 needs review", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.MP4FilePath = ""; return e }(),
			want:   MediaStateReview,
		},
		{
			name: "completed conversion without size needs review", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.MP4FileSize = 0; return e }(),
			want:   MediaStateReview,
		},
		{
			name: "completed conversion without duration needs review", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.MP4DurationSeconds = 0; return e }(),
			want:   MediaStateReview,
		},
		{
			name: "missing MP4 after original removal is removed", period: period,
			replay: func() PeriodRecordingMediaEvidence {
				e := matching
				e.MP4FilePath = ""
				e.OriginalDeleted = true
				return e
			}(),
			want: MediaStateRemoved,
		},
		{
			name: "open storage warning needs review", period: period,
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.HasOpenMediaStorageAlert = true; return e }(),
			want:   MediaStateReview,
		},
		{
			name: "new explicit generation overrides stale storage block", period: PeriodRecording{
				ID: periodID, DvrID: 7, CameraID: 9, Status: "failed", StatusMessage: automaticRecoveryStorageUnavailable, ReplaySessionID: 13,
			},
			replay: func() PeriodRecordingMediaEvidence { e := matching; e.CaptureGeneration = 1; return e }(),
			want:   MediaStateAvailable,
		},
		{
			name: "blocked replay requires durable no-start proof", period: PeriodRecording{
				ID: periodID, DvrID: 7, CameraID: 9, Status: "failed", StatusMessage: automaticRecoveryStorageUnavailable, ReplaySessionID: 13,
			},
			replay: func() PeriodRecordingMediaEvidence {
				e := matching
				e.Status = "failed"
				e.ConversionError = automaticRecoveryStorageUnavailable
				e.PeriodRunUnstartedForID = periodID
				return e
			}(),
			want: MediaStateBlocked,
		},
		{
			name: "storage warning without no-start proof is uncertain", period: PeriodRecording{
				ID: periodID, DvrID: 7, CameraID: 9, Status: "failed", StatusMessage: automaticRecoveryStorageUnavailable, ReplaySessionID: 13,
			},
			replay: func() PeriodRecordingMediaEvidence {
				e := matching
				e.Status = "failed"
				e.ConversionError = automaticRecoveryStorageUnavailable
				return e
			}(),
			want: MediaStateCaptureFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DerivePeriodRecordingMediaState(tt.period, tt.replay); got != tt.want {
				t.Fatalf("DerivePeriodRecordingMediaState()=%q want %q", got, tt.want)
			}
		})
	}
}
