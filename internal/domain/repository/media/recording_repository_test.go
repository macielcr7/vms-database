package media

import "testing"

func TestRecordingRepository_InterfaceCompiles(t *testing.T) {
	var _ RecordingRepository = (RecordingRepository)(nil)
}
