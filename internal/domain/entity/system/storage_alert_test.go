package system

import (
	"testing"
	"time"
)

func TestStorageConfirmationRequiresSeparatedMatchingEvidence(t *testing.T) {
	first := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	var confirmation StorageConfirmation
	if confirmed, changed := confirmation.Observe(first, true, DiskConfirmationWindow); confirmed || !changed {
		t.Fatal("first observation did not start confirmation")
	}
	if confirmed, changed := confirmation.Observe(first.Add(3*time.Second), true, DiskConfirmationWindow); confirmed || changed {
		t.Fatal("nearby report confirmed or replaced first evidence")
	}
	if confirmed, _ := confirmation.Observe(first.Add(5*time.Second), true, DiskConfirmationWindow); !confirmed {
		t.Fatal("separated matching observations did not confirm")
	}
	if confirmed, changed := confirmation.Observe(first.Add(10*time.Second), false, DiskConfirmationWindow); confirmed || !changed {
		t.Fatal("opposite evidence did not start confirmation again")
	}
	if confirmed, _ := confirmation.Observe(first.Add(16*time.Second), false, DiskConfirmationWindow); !confirmed {
		t.Fatal("separated recovery observations did not confirm")
	}
	if confirmed, changed := confirmation.Observe(first.Add(2*time.Hour), false, DiskConfirmationWindow); confirmed || !changed {
		t.Fatal("expired evidence did not start confirmation again")
	}
	if confirmed, _ := confirmation.Observe(first.Add(12*time.Hour), false, RecordingConfirmationWindow); !confirmed {
		t.Fatal("rotating camera data did not confirm within its window")
	}
}
