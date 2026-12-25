package devicehealth

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type receptionSink struct {
	err                        error
	writes, opens, resolutions int
}

func (r *receptionSink) ReportVideoReception(_ context.Context, user, scope uint64, items []domain.ReceptionSample) (domain.ReceptionResult, error) {
	r.writes++
	if user != 1 || scope != 2 || len(items) != 2 {
		return domain.ReceptionResult{}, errors.New("unexpected batch or scope")
	}
	return domain.ReceptionResult{Accepted: 2, Opened: []domain.Alert{{ID: 2}}, Resolved: []domain.Alert{{ID: 1}}}, r.err
}
func (r *receptionSink) NotifyAlertOpened(context.Context, domain.Alert)   { r.opens++ }
func (r *receptionSink) NotifyAlertResolved(context.Context, domain.Alert) { r.resolutions++ }

func TestReceptionNotifyOnlyCommittedChanges(t *testing.T) {
	sink := &receptionSink{err: errors.New("rollback")}
	now := time.Now()
	uc := ReportReceptionUseCase{Repo: sink, OpenedNotifier: sink, ResolvedNotifier: sink, Now: func() time.Time { return now }}
	sample := domain.ReceptionSample{SessionID: 3, CameraID: 4, Profile: "sub", ObservedAt: now, DurationMS: 4000, Received: 100}
	batch := []domain.ReceptionSample{sample, sample}
	if _, err := uc.Execute(t.Context(), 1, 2, batch); !errors.Is(err, ErrInvalidInput) || sink.writes != 0 {
		t.Fatal(err, sink)
	}
	batch[1].SessionID++
	batch[1].CameraID++
	if n, err := uc.Execute(t.Context(), 1, 2, batch); !errors.Is(err, sink.err) || n != 0 || sink.writes != 1 || sink.opens+sink.resolutions != 0 {
		t.Fatal(n, err, sink)
	}
	sink.err = nil
	if n, err := uc.Execute(t.Context(), 1, 2, batch); err != nil || n != 2 || sink.writes != 2 || sink.opens != 1 || sink.resolutions != 1 {
		t.Fatal(n, err, sink)
	}
}
