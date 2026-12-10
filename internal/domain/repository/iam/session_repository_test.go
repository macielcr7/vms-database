package iam

import "testing"

func TestSessionRepository_InterfaceCompiles(t *testing.T) {
	var _ SessionRepository = (SessionRepository)(nil)
}
