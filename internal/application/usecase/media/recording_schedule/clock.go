package recording_schedule

import (
	"time"

	portstime "github.com/macielcr7/vms-database/internal/application/port/time"
)

type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

func useClock(clock portstime.Clock) portstime.Clock {
	if clock == nil {
		return realClock{}
	}
	return clock
}
