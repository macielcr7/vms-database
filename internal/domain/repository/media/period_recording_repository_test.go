package media

import "testing"

func TestPeriodRecordingRepository_InterfaceCompiles(t *testing.T) {
	var _ PeriodRecordingRepository = (PeriodRecordingRepository)(nil)
}
