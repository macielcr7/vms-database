package media

import (
	"context"
	"errors"
	"testing"

	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type recoverySpy struct {
	t        *testing.T
	calls    []portssystem.ConversionRecovery
	notified []uint64
}

func (r *recoverySpy) ResolveRecoveredConversion(ctx context.Context, recovery portssystem.ConversionRecovery) (domainsystem.Alert, bool, error) {
	if _, ok := ctx.Deadline(); !ok {
		r.t.Fatal("unbounded alert recovery")
	}
	if err := ctx.Err(); err != nil {
		r.t.Fatalf("post-commit check was canceled with the caller: %v", err)
	}
	r.calls = append(r.calls, recovery)
	switch len(r.calls) {
	case 1:
		return domainsystem.Alert{ID: 7, Resolved: true}, true, nil
	case 2:
		return domainsystem.Alert{}, false, nil
	default:
		return domainsystem.Alert{}, false, errors.New("transient alert error")
	}
}

func (r *recoverySpy) NotifyAlertResolved(_ context.Context, a domainsystem.Alert) {
	r.notified = append(r.notified, a.ID)
}

func TestRecoveryAfterConfirmedCleanup(t *testing.T) {
	spy := &recoverySpy{t: t}
	h := (&MediaHandler{}).WithConversionAlertRecovery(usecasealert.ResolveRecoveredConversionUseCase{
		Repo: spy, ResolvedNotifier: spy,
	})
	yes, no, completed, converting := true, false, "completed", "converting"
	generation, zero := uint64(3), uint64(0)
	for _, input := range []struct {
		deleted *bool
		status  *string
		gen     *uint64
	}{
		{nil, &completed, &generation},
		{&no, &completed, &generation},
		{&yes, nil, &generation},
		{&yes, &converting, &generation},
		{&yes, &completed, nil},
		{&yes, &completed, &zero},
	} {
		h.recoverConversionAlert(t.Context(), "recording", 12, input.deleted, input.status, input.gen)
	}
	if len(spy.calls) != 0 {
		t.Fatalf("unexpected alert lookups: %+v", spy.calls)
	}
	lostResponse, cancel := context.WithCancel(t.Context())
	cancel()
	for i, kind := range []string{"recording", "recording", "replay"} {
		h.recoverConversionAlert(lostResponse, kind, 12, &yes, &completed, &generation)
		if len(spy.calls) != i+1 {
			t.Fatalf("alert lookups=%d, want %d", len(spy.calls), i+1)
		}
		got := spy.calls[i]
		if got.ResourceType != kind || got.ResourceID != 12 || got.Generation != 3 {
			t.Fatalf("unexpected recovery: %+v", got)
		}
	}
	if len(spy.notified) != 1 || spy.notified[0] != 7 {
		t.Fatalf("notified for duplicate or failed resolution: %v", spy.notified)
	}
}
