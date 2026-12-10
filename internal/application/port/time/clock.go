package time

import "time"

type Clock interface {
	Now() time.Time
}
