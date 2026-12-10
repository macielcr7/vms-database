package alert

import (
	"context"
	"errors"
	"fmt"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

var ErrInvalidInput = errors.New("invalid input")

type UpsertInput struct {
	AlertType    string
	Severity     domainsystem.AlertSeverity
	Title        string
	Message      string
	Source       string
	ResourceType *string
	ResourceID   *uint64
}

type UpsertOutput struct {
	Alert        domainsystem.Alert
	Deduplicated bool
}

type UpsertUseCase struct {
	Repo           portssystem.SystemAlertRepository
	OpenedNotifier portnotification.AlertNotifier
	RepeatNotifier portnotification.AlertNotifier
}

func (uc UpsertUseCase) Execute(ctx context.Context, in UpsertInput) (UpsertOutput, error) {
	if uc.Repo == nil {
		return UpsertOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	params, err := domainsystem.NewAlertUpsertParams(domainsystem.AlertUpsertParams{
		AlertType:    in.AlertType,
		Severity:     in.Severity,
		Title:        in.Title,
		Message:      in.Message,
		Source:       in.Source,
		ResourceType: in.ResourceType,
		ResourceID:   in.ResourceID,
	})
	if err != nil {
		return UpsertOutput{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	alert, deduplicated, err := uc.Repo.UpsertOpen(ctx, params)
	if err != nil {
		return UpsertOutput{}, err
	}
	if !deduplicated && uc.OpenedNotifier != nil {
		uc.OpenedNotifier.NotifyAlertOpened(ctx, alert)
	}
	if deduplicated && uc.RepeatNotifier != nil {
		uc.RepeatNotifier.NotifyAlertOpened(ctx, alert)
	}

	return UpsertOutput{Alert: alert, Deduplicated: deduplicated}, nil
}
