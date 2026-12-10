package media

import "testing"

func TestReplaySessionRepository_InterfaceCompiles(t *testing.T) {
	var _ ReplaySessionRepository = (ReplaySessionRepository)(nil)
}
