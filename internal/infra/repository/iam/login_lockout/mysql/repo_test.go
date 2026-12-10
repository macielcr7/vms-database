package mysql

import (
	"testing"
	"time"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

func TestNew_WithNilDBReturnsEmptyRepository(t *testing.T) {
	t.Parallel()

	repo := New(nil)
	if repo == nil || repo.db != nil {
		t.Fatalf("repo=%+v", repo)
	}
}

func TestProgressiveLockoutDuration(t *testing.T) {
	t.Parallel()

	policy := portsiam.LoginLockoutPolicy{
		BaseLockoutSeconds: 60,
		MaxLockoutSeconds:  300,
	}

	cases := map[uint32]time.Duration{
		0: 60 * time.Second,
		1: 60 * time.Second,
		2: 120 * time.Second,
		3: 240 * time.Second,
		4: 300 * time.Second,
	}

	for level, want := range cases {
		if got := progressiveLockoutDuration(level, policy); got != want {
			t.Fatalf("level=%d got=%v want=%v", level, got, want)
		}
	}
}

func TestNullTime(t *testing.T) {
	t.Parallel()

	if got := nullTime(time.Time{}); got.Valid {
		t.Fatalf("expected invalid null time")
	}

	source := time.Date(2026, 3, 14, 10, 0, 0, 0, time.FixedZone("x", -3*3600))
	got := nullTime(source)
	if !got.Valid || !got.Time.Equal(source.UTC()) {
		t.Fatalf("got=%+v want=%v", got, source.UTC())
	}
}
