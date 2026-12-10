package alert

import (
	"context"
	"errors"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

func TestListUseCase_ValidatesResourcePair(t *testing.T) {
	resourceType := "camera"
	uc := ListUseCase{Repo: &fakeAlertListRepo{}}

	_, err := uc.Execute(context.Background(), ListInput{
		ResourceType: &resourceType,
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListUseCase_RejectsLimitAboveMax(t *testing.T) {
	uc := ListUseCase{Repo: &fakeAlertListRepo{}}
	_, err := uc.Execute(context.Background(), ListInput{Limit: maxListLimit + 1})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestListUseCase_NormalizesResourceTypeAndDefaultLimit(t *testing.T) {
	severity := domainsystem.AlertSeverityCritical
	source := " vms-engine "
	alertType := " CAMERA_OFFLINE "
	resourceType := " camera "
	resourceID := uint64(9)
	repo := &fakeAlertListRepo{
		listFn: func(_ context.Context, filter portssystem.ListAlertsFilter) ([]domainsystem.Alert, error) {
			if filter.Severity == nil || *filter.Severity != domainsystem.AlertSeverityCritical {
				t.Fatalf("severity=%v", filter.Severity)
			}
			if filter.Source == nil || *filter.Source != "vms-engine" {
				t.Fatalf("source=%v", filter.Source)
			}
			if filter.AlertType == nil || *filter.AlertType != "CAMERA_OFFLINE" {
				t.Fatalf("alertType=%v", filter.AlertType)
			}
			if filter.ResourceType == nil || *filter.ResourceType != "camera" {
				t.Fatalf("resourceType=%v", filter.ResourceType)
			}
			if filter.ResourceID == nil || *filter.ResourceID != 9 {
				t.Fatalf("resourceID=%v", filter.ResourceID)
			}
			if filter.Limit != defaultListLimit {
				t.Fatalf("limit=%d", filter.Limit)
			}
			return []domainsystem.Alert{{ID: 1}}, nil
		},
	}
	uc := ListUseCase{Repo: repo}

	items, err := uc.Execute(context.Background(), ListInput{
		Severity:     &severity,
		Source:       &source,
		AlertType:    &alertType,
		ResourceType: &resourceType,
		ResourceID:   &resourceID,
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(items) != 1 || items[0].ID != 1 {
		t.Fatalf("items=%+v", items)
	}
}

func TestListUseCase_RejectsInvalidSeverity(t *testing.T) {
	severity := domainsystem.AlertSeverity("broken")
	uc := ListUseCase{Repo: &fakeAlertListRepo{}}

	_, err := uc.Execute(context.Background(), ListInput{Severity: &severity})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

type fakeAlertListRepo struct {
	listFn func(context.Context, portssystem.ListAlertsFilter) ([]domainsystem.Alert, error)
}

func (f *fakeAlertListRepo) UpsertOpen(context.Context, domainsystem.AlertUpsertParams) (domainsystem.Alert, bool, error) {
	panic("not used")
}

func (f *fakeAlertListRepo) List(ctx context.Context, filter portssystem.ListAlertsFilter) ([]domainsystem.Alert, error) {
	if f.listFn != nil {
		return f.listFn(ctx, filter)
	}
	return nil, nil
}

func (f *fakeAlertListRepo) Count(context.Context, portssystem.ListAlertsFilter) (uint64, error) {
	return 0, nil
}

func (f *fakeAlertListRepo) Get(context.Context, uint64) (domainsystem.Alert, error) {
	panic("not used")
}

func (f *fakeAlertListRepo) Acknowledge(context.Context, uint64, portssystem.AcknowledgeAlertParams) (domainsystem.Alert, bool, error) {
	panic("not used")
}

func (f *fakeAlertListRepo) Resolve(context.Context, uint64, portssystem.ResolveAlertParams) (domainsystem.Alert, bool, error) {
	panic("not used")
}
