package idempotency

import "testing"

func TestKeyRepository_InterfaceCompiles(t *testing.T) {
	var _ KeyRepository = (KeyRepository)(nil)
}
