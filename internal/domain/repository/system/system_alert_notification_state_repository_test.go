package system

import (
	"context"
	"testing"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type fakeAlertNotificationStateRepository struct{}

func (fakeAlertNotificationStateRepository) FindNotificationState(context.Context, uint64, string) (domainsystem.AlertNotificationState, bool, error) {
	return domainsystem.AlertNotificationState{}, false, nil
}

func (fakeAlertNotificationStateRepository) UpsertNotificationState(context.Context, domainsystem.AlertNotificationStateUpsertParams) (domainsystem.AlertNotificationState, error) {
	return domainsystem.AlertNotificationState{}, nil
}

func (fakeAlertNotificationStateRepository) SetNotificationStateRemoteResource(context.Context, domainsystem.AlertNotificationStateRemoteResourceParams) (domainsystem.AlertNotificationState, bool, error) {
	return domainsystem.AlertNotificationState{}, false, nil
}

func TestAlertNotificationStateRepository_Contract(t *testing.T) {
	var repo AlertNotificationStateRepository = fakeAlertNotificationStateRepository{}
	if repo == nil {
		t.Fatalf("expected repository implementation")
	}
}
