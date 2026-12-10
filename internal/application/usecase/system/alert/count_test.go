package alert

import (
	"context"
	"errors"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

func TestCountUseCase_NormalizesFilters(t *testing.T) {
	severity := domainsystem.AlertSeverityHigh
	source := " vms-scheduler "
	alertType := " MEDIA_MISSING "
	resourceType := " recording "
	resourceID := uint64(55)

	uc := CountUseCase{
		Repo: fakeCountRepo(func(_ context.Context, filter portssystem.ListAlertsFilter) (uint64, error) {
			if filter.Severity == nil || *filter.Severity != domainsystem.AlertSeverityHigh {
				t.Fatalf("severity=%v", filter.Severity)
			}
			if filter.Source == nil || *filter.Source != "vms-scheduler" {
				t.Fatalf("source=%v", filter.Source)
			}
			if filter.AlertType == nil || *filter.AlertType != "MEDIA_MISSING" {
				t.Fatalf("alertType=%v", filter.AlertType)
			}
			if filter.ResourceType == nil || *filter.ResourceType != "recording" {
				t.Fatalf("resourceType=%v", filter.ResourceType)
			}
			if filter.ResourceID == nil || *filter.ResourceID != 55 {
				t.Fatalf("resourceID=%v", filter.ResourceID)
			}
			return 8, nil
		}),
	}

	total, err := uc.Execute(context.Background(), CountInput{
		Severity:     &severity,
		Source:       &source,
		AlertType:    &alertType,
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if total != 8 {
		t.Fatalf("total=%d", total)
	}
}

func TestCountUseCase_RejectsInvalidSeverity(t *testing.T) {
	severity := domainsystem.AlertSeverity("broken")
	uc := CountUseCase{Repo: fakeCountRepo(nil)}

	_, err := uc.Execute(context.Background(), CountInput{Severity: &severity})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

type fakeCountRepo func(context.Context, portssystem.ListAlertsFilter) (uint64, error)

func (f fakeCountRepo) Count(ctx context.Context, filter portssystem.ListAlertsFilter) (uint64, error) {
	if f != nil {
		return f(ctx, filter)
	}
	return 0, nil
}
