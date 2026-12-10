package idempotency

import "testing"

func TestKey_ZeroValues(t *testing.T) {
	var k Key
	if k.Scope != "" || k.Key != "" {
		t.Fatalf("expected zero-value strings")
	}
}
