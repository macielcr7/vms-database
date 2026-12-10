package security

import "testing"

func TestBcryptPasswordHasher_smoke(t *testing.T) {
	h := BcryptPasswordHasher{}
	hash, err := h.Hash("secret")
	if err != nil {
		t.Fatalf("hash error: %v", err)
	}
	if err := h.Compare(hash, "secret"); err != nil {
		t.Fatalf("compare error: %v", err)
	}
	if err := h.Compare(hash, "wrong"); err == nil {
		t.Fatalf("expected compare error")
	}
}
