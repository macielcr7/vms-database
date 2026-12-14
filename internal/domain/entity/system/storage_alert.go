package system

import "time"

const (
	DvrStorageFailure      = "DVR_STORAGE_FAILURE"
	CameraRecordingStopped = "CAMERA_RECORDING_STOPPED"

	minStorageConfirmationGap = 5 * time.Second
	DiskConfirmationWindow    = 30 * time.Minute
	// At the slowest nominal cadence, four schedule reads per poll cover
	// 256 channels in just under eleven hours.
	RecordingConfirmationWindow = 12 * time.Hour
)

// StorageConfirmation records the first piece of evidence for a transition.
type StorageConfirmation struct {
	Since   time.Time
	Failing bool
}

// Observe requires a second matching observation within the confirmation window.
// Too-close observations leave the first evidence in place.
func (s *StorageConfirmation) Observe(at time.Time, failing bool, window time.Duration) (confirmed, changed bool) {
	if !at.After(s.Since) {
		return false, false
	}
	gap := at.Sub(s.Since)
	if s.Since.IsZero() || s.Failing != failing || gap > window {
		*s = StorageConfirmation{Since: at, Failing: failing}
		return false, true
	}
	return gap >= minStorageConfirmationGap, false
}
