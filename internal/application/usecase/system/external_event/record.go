package external_event

import (
	"context"
	"errors"
	"fmt"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

var ErrInvalidInput = errors.New("invalid input")

type RecordInput struct {
	AlertID        uint64
	EventType      string
	Severity       domainsystem.AlertSeverity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	Deduplicated   bool
	CorrelationID  *string
	RequestID      *string
	IdempotencyKey *string
	SourceService  *string
	RawPayloadJSON string
}

type RecordUseCase struct {
	Repo portssystem.SystemExternalEventRepository
}

func (uc RecordUseCase) Execute(ctx context.Context, in RecordInput) (domainsystem.ExternalEvent, error) {
	if uc.Repo == nil {
		return domainsystem.ExternalEvent{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	params, err := domainsystem.NewExternalEventCreateParams(domainsystem.ExternalEventCreateParams{
		AlertID:        in.AlertID,
		EventType:      in.EventType,
		Severity:       in.Severity,
		Title:          in.Title,
		Message:        in.Message,
		Source:         in.Source,
		ResourceType:   in.ResourceType,
		ResourceID:     in.ResourceID,
		Deduplicated:   in.Deduplicated,
		CorrelationID:  in.CorrelationID,
		RequestID:      in.RequestID,
		IdempotencyKey: in.IdempotencyKey,
		SourceService:  in.SourceService,
		RawPayloadJSON: in.RawPayloadJSON,
	})
	if err != nil {
		return domainsystem.ExternalEvent{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	return uc.Repo.CreateExternalEvent(ctx, portssystem.ExternalEventCreateParams{
		AlertID:        params.AlertID,
		EventType:      params.EventType,
		Severity:       params.Severity,
		Title:          params.Title,
		Message:        params.Message,
		Source:         params.Source,
		ResourceType:   params.ResourceType,
		ResourceID:     params.ResourceID,
		Deduplicated:   params.Deduplicated,
		CorrelationID:  params.CorrelationID,
		RequestID:      params.RequestID,
		IdempotencyKey: params.IdempotencyKey,
		SourceService:  params.SourceService,
		RawPayloadJSON: params.RawPayloadJSON,
	})
}
