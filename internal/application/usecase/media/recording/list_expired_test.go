package recording

import (
	"context"
	"errors"
	"testing"
	"time"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

type listExpiredRecordingRepoSpy struct {
	fakeRecordingRepo
	referenceTime        time.Time
	defaultRetentionDays uint32
	statuses             []string
	conversionStatuses   []string
	limit                uint32
	items                []domainmedia.Recording
	err                  error
}

func (s *listExpiredRecordingRepoSpy) ListExpired(_ context.Context, referenceTime time.Time, defaultRetentionDays uint32, statuses []string, conversionStatuses []string, limit uint32) ([]domainmedia.Recording, error) {
	s.referenceTime = referenceTime
	s.defaultRetentionDays = defaultRetentionDays
	s.statuses = append([]string(nil), statuses...)
	s.conversionStatuses = append([]string(nil), conversionStatuses...)
	s.limit = limit
	return s.items, s.err
}

func TestListExpiredUseCase_RequiresRepo(t *testing.T) {
	_, err := (ListExpiredUseCase{}).Execute(context.Background(), ListExpiredInput{ReferenceTime: time.Now(), DefaultRetentionDays: 30})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListExpiredUseCase_RequiresReferenceTime(t *testing.T) {
	_, err := (ListExpiredUseCase{Repo: &listExpiredRecordingRepoSpy{}}).Execute(context.Background(), ListExpiredInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListExpiredUseCase_RequiresDefaultRetentionDays(t *testing.T) {
	_, err := (ListExpiredUseCase{Repo: &listExpiredRecordingRepoSpy{}}).Execute(context.Background(), ListExpiredInput{ReferenceTime: time.Now()})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListExpiredUseCase_NormalizesTimeAndDelegates(t *testing.T) {
	repo := &listExpiredRecordingRepoSpy{items: []domainmedia.Recording{{ID: 1}}}
	referenceTime := time.Date(2026, 3, 14, 10, 0, 0, 0, time.FixedZone("x", -3*3600))

	items, err := (ListExpiredUseCase{Repo: repo}).Execute(context.Background(), ListExpiredInput{
		ReferenceTime:        referenceTime,
		DefaultRetentionDays: 45,
		Statuses:             []string{"completed"},
		ConversionStatuses:   []string{"completed"},
		Limit:                12,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].ID != 1 {
		t.Fatalf("items=%+v", items)
	}
	if !repo.referenceTime.Equal(referenceTime.UTC()) || repo.defaultRetentionDays != 45 || repo.limit != 12 {
		t.Fatalf("referenceTime=%v defaultRetentionDays=%d limit=%d", repo.referenceTime, repo.defaultRetentionDays, repo.limit)
	}
}
