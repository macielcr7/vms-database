package lease

import "testing"

func TestNewAcquireOrRenewParams_NormalizesTTL(t *testing.T) {
	params, err := NewAcquireOrRenewParams(AcquireOrRenewParams{
		DvrID:     1,
		EngineID:  " engine-1 ",
		OwnerAddr: " host:50052 ",
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if params.TTLSeconds != DefaultTTLSeconds {
		t.Fatalf("ttl_seconds=%d want %d", params.TTLSeconds, DefaultTTLSeconds)
	}
	if params.EngineID != "engine-1" {
		t.Fatalf("engine_id=%q want engine-1", params.EngineID)
	}
	if params.OwnerAddr != "host:50052" {
		t.Fatalf("owner_addr=%q want host:50052", params.OwnerAddr)
	}
}

func TestNewAcquireOrRenewParams_ClampsTTL(t *testing.T) {
	params, err := NewAcquireOrRenewParams(AcquireOrRenewParams{
		DvrID:      1,
		EngineID:   "engine-1",
		OwnerAddr:  "host:50052",
		TTLSeconds: MaxTTLSeconds + 10,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if params.TTLSeconds != MaxTTLSeconds {
		t.Fatalf("ttl_seconds=%d want %d", params.TTLSeconds, MaxTTLSeconds)
	}
}

func TestNewAcquireOrRenewParams_RejectsZeroExpectedFencingToken(t *testing.T) {
	token := uint64(0)
	_, err := NewAcquireOrRenewParams(AcquireOrRenewParams{
		DvrID:                1,
		EngineID:             "engine-1",
		OwnerAddr:            "host:50052",
		ExpectedFencingToken: &token,
	})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestNewReleaseParams_ValidatesInput(t *testing.T) {
	_, err := NewReleaseParams(ReleaseParams{})
	if err == nil {
		t.Fatalf("expected error")
	}
}
