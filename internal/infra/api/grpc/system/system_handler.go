package system

import (
	"context"
	"errors"
	"strings"
	"time"

	portnotification "github.com/macielcr7/vms-database/internal/application/port/notification"
	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	usecaseconfig "github.com/macielcr7/vms-database/internal/application/usecase/system/config"
	usecasedevicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	usecaseevent "github.com/macielcr7/vms-database/internal/application/usecase/system/event"
	usecaseexternalevent "github.com/macielcr7/vms-database/internal/application/usecase/system/external_event"
	usecasestorageincident "github.com/macielcr7/vms-database/internal/application/usecase/system/storage_incident"
	usecasewebhook "github.com/macielcr7/vms-database/internal/application/usecase/system/webhook"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const replayMaxRangeSecondsKey = "replay.max_range_seconds"
const mediaAutoConversionEnabledKey = "media.auto_conversion_enabled"
const recordingRetentionDaysKey = "recording.retention_days"
const recordingProfilesKey = "recording.profiles"
const recordingAutoCleanupKey = "recording.auto_cleanup"
const alertSlackMaintenanceCalendarKey = "alerts.slack.maintenance_calendar_utc"
const alertEmailMaintenanceCalendarKey = "alerts.email.maintenance_calendar_utc"
const engineRebalanceDrainingEngineIDsKey = "engine.rebalance.draining_engine_ids"
const engineRebalanceDrainingPodNamesKey = "engine.rebalance.draining_pod_names"
const engineRebalanceEvacuationEngineIDKey = "engine.rebalance.evacuation_engine_id"
const engineRebalanceEvacuationPodNameKey = "engine.rebalance.evacuation_pod_name"
const engineRebalanceEvacuationStartedAtKey = "engine.rebalance.evacuation_started_at"
const engineRebalanceEvacuationRequestedByKey = "engine.rebalance.evacuation_requested_by"
const engineRebalanceEvacuationReadyForStopAtKey = "engine.rebalance.evacuation_ready_for_stop_at"
const engineRebalanceEvacuationReadyForStopByKey = "engine.rebalance.evacuation_ready_for_stop_by"
const engineRebalanceLastCompletedEngineIDKey = "engine.rebalance.last_completed_engine_id"
const engineRebalanceLastCompletedPodNameKey = "engine.rebalance.last_completed_pod_name"
const engineRebalanceLastCompletedAtKey = "engine.rebalance.last_completed_at"
const engineRebalanceLastCompletedByKey = "engine.rebalance.last_completed_by"

type SystemHandler struct {
	systempb.UnimplementedVmsDatabaseSystemServiceServer
	ucGetValue                    GetValueExecutor
	ucSetValue                    SetValueExecutor
	ucCoverage                    usecasealert.RecordingCoverageUseCase
	ucUpsertAlert                 UpsertAlertExecutor
	ucListAlerts                  ListAlertsExecutor
	ucCountAlerts                 CountAlertsExecutor
	ucAckAlert                    AcknowledgeAlertExecutor
	ucResolve                     ResolveAlertExecutor
	ucRecordExternal              RecordExternalEventExecutor
	ucListEvents                  ListEventsExecutor
	ucListEventAcks               ListEventAcknowledgementsExecutor
	ucAckEvent                    AcknowledgeEventExecutor
	ucResolveEvent                ResolveEventExecutor
	ucListDeviceHealth            ListDeviceHealthEventsExecutor
	ucGetDeviceHealthSnapshots    GetDeviceHealthSnapshotsExecutor
	ucListFleetInventory          usecasedevicehealth.ListFleetInventoryUseCase
	ucReportConnectivity          usecasedevicehealth.ReportConnectivityUseCase
	ucReportReception             usecasedevicehealth.ReportReceptionUseCase
	ucListReception               usecasedevicehealth.ListReceptionUseCase
	ucReportStorage               usecasedevicehealth.ReportStorageUseCase
	ucStorageIncidents            usecasestorageincident.UseCase
	ucUpsertDeviceHealthSnapshots UpsertDeviceHealthSnapshotsExecutor
	ucListWebhooks                ListWebhookEndpointsExecutor
	ucCreateWebhook               CreateWebhookEndpointExecutor
	ucUpdateWebhook               UpdateWebhookEndpointExecutor
	ucDeleteWebhook               DeleteWebhookEndpointExecutor
	ucListDeliveries              ListWebhookDeliveriesExecutor
	ucTestWebhook                 TestWebhookEndpointExecutor
	ucRetryWebhook                RetryWebhookDeliveryExecutor

	allowedKeys  map[string]struct{}
	writableKeys map[string]struct{}
}

type GetValueExecutor interface {
	Execute(ctx context.Context, in usecaseconfig.GetValueInput) (string, error)
}

type SetValueExecutor interface {
	Execute(ctx context.Context, in usecaseconfig.SetValueInput) error
}

type UpsertAlertExecutor interface {
	Execute(ctx context.Context, in usecasealert.UpsertInput) (usecasealert.UpsertOutput, error)
}

type ListAlertsExecutor interface {
	Execute(ctx context.Context, in usecasealert.ListInput) ([]domainsystem.Alert, error)
}

type CountAlertsExecutor interface {
	Execute(ctx context.Context, in usecasealert.CountInput) (uint64, error)
}

type AcknowledgeAlertExecutor interface {
	Execute(ctx context.Context, in usecasealert.AcknowledgeInput) (usecasealert.AcknowledgeOutput, error)
}

type ResolveAlertExecutor interface {
	Execute(ctx context.Context, in usecasealert.ResolveInput) (usecasealert.ResolveOutput, error)
}

type RecordExternalEventExecutor interface {
	Execute(ctx context.Context, in usecaseexternalevent.RecordInput) (domainsystem.ExternalEvent, error)
}

type ListEventsExecutor interface {
	Execute(ctx context.Context, in usecaseevent.ListInput) ([]domainsystem.Event, error)
}

type ListEventAcknowledgementsExecutor interface {
	Execute(ctx context.Context, in usecaseevent.ListAcknowledgementsInput) ([]domainsystem.EventAcknowledgement, error)
}

type AcknowledgeEventExecutor interface {
	Execute(ctx context.Context, in usecaseevent.AcknowledgeInput) (usecaseevent.AcknowledgeOutput, error)
}

type ResolveEventExecutor interface {
	Execute(ctx context.Context, in usecaseevent.ResolveInput) (usecaseevent.ResolveOutput, error)
}

type ListDeviceHealthEventsExecutor interface {
	Execute(ctx context.Context, in usecasedevicehealth.ListInput) (usecasedevicehealth.ListOutput, error)
}

type GetDeviceHealthSnapshotsExecutor interface {
	Execute(ctx context.Context, in usecasedevicehealth.GetSnapshotsInput) ([]domainsystem.DeviceHealthSnapshot, error)
}

type UpsertDeviceHealthSnapshotsExecutor interface {
	Execute(ctx context.Context, in usecasedevicehealth.UpsertSnapshotsInput) ([]domainsystem.DeviceHealthSnapshot, error)
}

type ListWebhookEndpointsExecutor interface {
	Execute(ctx context.Context, in usecasewebhook.ListEndpointsInput) ([]domainsystem.WebhookEndpoint, error)
}

type CreateWebhookEndpointExecutor interface {
	Execute(ctx context.Context, in domainsystem.WebhookEndpointParams) (domainsystem.WebhookEndpoint, error)
}

type UpdateWebhookEndpointExecutor interface {
	Execute(ctx context.Context, in usecasewebhook.UpdateEndpointInput) (domainsystem.WebhookEndpoint, error)
}

type DeleteWebhookEndpointExecutor interface {
	Execute(ctx context.Context, endpointID uint64) (bool, error)
}

type ListWebhookDeliveriesExecutor interface {
	Execute(ctx context.Context, in usecasewebhook.ListDeliveriesInput) ([]domainsystem.WebhookDelivery, error)
}

type TestWebhookEndpointExecutor interface {
	Execute(ctx context.Context, in usecasewebhook.TestEndpointInput) (domainsystem.WebhookDelivery, error)
}

type RetryWebhookDeliveryExecutor interface {
	Execute(ctx context.Context, deliveryID uint64) (domainsystem.WebhookDelivery, error)
}

func NewSystemHandler(configRepo portssystem.SystemConfigRepository, alertRepo portssystem.SystemAlertRepository, webhookRepo portssystem.SystemWebhookRepository, webhookTester usecasewebhook.EndpointTester, openedNotifier portnotification.AlertNotifier, repeatNotifier portnotification.AlertNotifier, acknowledgedNotifier portnotification.AcknowledgedAlertNotifier, resolvedNotifier portnotification.ResolvedAlertNotifier) *SystemHandler {
	allowed := map[string]struct{}{
		replayMaxRangeSecondsKey:                   {},
		mediaAutoConversionEnabledKey:              {},
		recordingRetentionDaysKey:                  {},
		recordingProfilesKey:                       {},
		recordingAutoCleanupKey:                    {},
		alertSlackMaintenanceCalendarKey:           {},
		alertEmailMaintenanceCalendarKey:           {},
		engineRebalanceDrainingEngineIDsKey:        {},
		engineRebalanceDrainingPodNamesKey:         {},
		engineRebalanceEvacuationEngineIDKey:       {},
		engineRebalanceEvacuationPodNameKey:        {},
		engineRebalanceEvacuationStartedAtKey:      {},
		engineRebalanceEvacuationRequestedByKey:    {},
		engineRebalanceEvacuationReadyForStopAtKey: {},
		engineRebalanceEvacuationReadyForStopByKey: {},
		engineRebalanceLastCompletedEngineIDKey:    {},
		engineRebalanceLastCompletedPodNameKey:     {},
		engineRebalanceLastCompletedAtKey:          {},
		engineRebalanceLastCompletedByKey:          {},
	}
	writable := map[string]struct{}{
		mediaAutoConversionEnabledKey:              {},
		recordingRetentionDaysKey:                  {},
		recordingProfilesKey:                       {},
		alertSlackMaintenanceCalendarKey:           {},
		alertEmailMaintenanceCalendarKey:           {},
		engineRebalanceDrainingEngineIDsKey:        {},
		engineRebalanceDrainingPodNamesKey:         {},
		engineRebalanceEvacuationEngineIDKey:       {},
		engineRebalanceEvacuationPodNameKey:        {},
		engineRebalanceEvacuationStartedAtKey:      {},
		engineRebalanceEvacuationRequestedByKey:    {},
		engineRebalanceEvacuationReadyForStopAtKey: {},
		engineRebalanceEvacuationReadyForStopByKey: {},
		engineRebalanceLastCompletedEngineIDKey:    {},
		engineRebalanceLastCompletedPodNameKey:     {},
		engineRebalanceLastCompletedAtKey:          {},
		engineRebalanceLastCompletedByKey:          {},
	}

	escalatedNotifier, _ := openedNotifier.(portnotification.EscalatedAlertNotifier)
	var deviceHealthRepo portssystem.SystemDeviceHealthEventRepository
	if alertRepo != nil {
		if typed, ok := alertRepo.(portssystem.SystemDeviceHealthEventRepository); ok {
			deviceHealthRepo = typed
		}
	}
	var deviceHealthSnapshotRepo portssystem.SystemDeviceHealthSnapshotRepository
	if alertRepo != nil {
		if typed, ok := alertRepo.(portssystem.SystemDeviceHealthSnapshotRepository); ok {
			deviceHealthSnapshotRepo = typed
		}
	}
	coverageRepo, _ := alertRepo.(portssystem.RecordingCoverageRepository)
	connectivityRepo, _ := alertRepo.(portssystem.DeviceConnectivityRepository)
	receptionWriter, _ := alertRepo.(portssystem.ReceptionWriter)
	receptionReader, _ := alertRepo.(portssystem.ReceptionReader)
	storageRepo, _ := alertRepo.(portssystem.DeviceStorageRepository)
	storageIncidentRepo, _ := alertRepo.(portssystem.StorageIncidentRepository)
	inventoryRepo, _ := alertRepo.(portssystem.FleetInventoryRepository)
	var externalEventRepo portssystem.SystemExternalEventRepository
	if alertRepo != nil {
		if typed, ok := alertRepo.(portssystem.SystemExternalEventRepository); ok {
			externalEventRepo = typed
		}
	}
	var eventRepo portssystem.SystemEventRepository
	if alertRepo != nil {
		if typed, ok := alertRepo.(portssystem.SystemEventRepository); ok {
			eventRepo = typed
		}
	}

	return &SystemHandler{
		ucGetValue:                    usecaseconfig.GetValueUseCase{Repo: configRepo},
		ucSetValue:                    usecaseconfig.SetValueUseCase{Repo: configRepo},
		ucCoverage:                    usecasealert.RecordingCoverageUseCase{Repo: coverageRepo, OpenedNotifier: openedNotifier, ResolvedNotifier: resolvedNotifier},
		ucUpsertAlert:                 usecasealert.UpsertUseCase{Repo: alertRepo, OpenedNotifier: openedNotifier, RepeatNotifier: repeatNotifier},
		ucListAlerts:                  usecasealert.ListUseCase{Repo: alertRepo},
		ucCountAlerts:                 usecasealert.CountUseCase{Repo: alertRepo},
		ucAckAlert:                    usecasealert.AcknowledgeUseCase{Repo: alertRepo, AcknowledgedNotifier: acknowledgedNotifier},
		ucResolve:                     usecasealert.ResolveUseCase{Repo: alertRepo, ResolvedNotifier: resolvedNotifier},
		ucRecordExternal:              usecaseexternalevent.RecordUseCase{Repo: externalEventRepo},
		ucListEvents:                  usecaseevent.ListUseCase{Repo: eventRepo},
		ucListEventAcks:               usecaseevent.ListAcknowledgementsUseCase{Repo: eventRepo},
		ucAckEvent:                    usecaseevent.AcknowledgeUseCase{Repo: eventRepo},
		ucResolveEvent:                usecaseevent.ResolveUseCase{Repo: eventRepo},
		ucListDeviceHealth:            usecasedevicehealth.ListUseCase{Repo: deviceHealthRepo},
		ucGetDeviceHealthSnapshots:    usecasedevicehealth.GetSnapshotsUseCase{Repo: deviceHealthSnapshotRepo},
		ucListFleetInventory:          usecasedevicehealth.ListFleetInventoryUseCase{Repo: inventoryRepo},
		ucReportReception:             usecasedevicehealth.ReportReceptionUseCase{Repo: receptionWriter, OpenedNotifier: openedNotifier, ResolvedNotifier: resolvedNotifier},
		ucListReception:               usecasedevicehealth.ListReceptionUseCase{Repo: receptionReader},
		ucReportConnectivity:          usecasedevicehealth.ReportConnectivityUseCase{Repo: connectivityRepo, OpenedNotifier: openedNotifier, EscalatedNotifier: escalatedNotifier, ResolvedNotifier: resolvedNotifier},
		ucReportStorage:               usecasedevicehealth.ReportStorageUseCase{Repo: storageRepo, OpenedNotifier: openedNotifier, ResolvedNotifier: resolvedNotifier},
		ucStorageIncidents:            usecasestorageincident.UseCase{Repo: storageIncidentRepo},
		ucUpsertDeviceHealthSnapshots: usecasedevicehealth.UpsertSnapshotsUseCase{Repo: deviceHealthSnapshotRepo},
		ucListWebhooks:                usecasewebhook.ListEndpointsUseCase{Repo: webhookRepo},
		ucCreateWebhook:               usecasewebhook.CreateEndpointUseCase{Repo: webhookRepo},
		ucUpdateWebhook:               usecasewebhook.UpdateEndpointUseCase{Repo: webhookRepo},
		ucDeleteWebhook:               usecasewebhook.DeleteEndpointUseCase{Repo: webhookRepo},
		ucListDeliveries:              usecasewebhook.ListDeliveriesUseCase{Repo: webhookRepo},
		ucTestWebhook:                 usecasewebhook.TestEndpointUseCase{Tester: webhookTester},
		ucRetryWebhook:                usecasewebhook.RetryDeliveryUseCase{Repo: webhookRepo, Alerts: alertRepo, Tester: webhookTester},
		allowedKeys:                   allowed,
		writableKeys:                  writable,
	}
}

func (h *SystemHandler) Register(s *grpc.Server) {
	systempb.RegisterVmsDatabaseSystemServiceServer(s, h)
}

func (h *SystemHandler) GetSystemConfigValue(ctx context.Context, req *systempb.GetSystemConfigValueRequest) (*systempb.GetSystemConfigValueResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	key := strings.TrimSpace(req.GetKey())
	if key == "" {
		return nil, status.Error(codes.InvalidArgument, "key is required")
	}

	if _, ok := h.allowedKeys[key]; !ok {
		return nil, status.Error(codes.PermissionDenied, "key not allowed")
	}

	value, err := h.ucGetValue.Execute(ctx, usecaseconfig.GetValueInput{Key: key})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "config not found")
		}
		if errors.Is(err, usecaseconfig.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &systempb.GetSystemConfigValueResponse{Key: key, Value: value}, nil
}

func (h *SystemHandler) SetSystemConfigValue(ctx context.Context, req *systempb.SetSystemConfigValueRequest) (*systempb.SetSystemConfigValueResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	key := strings.TrimSpace(req.GetKey())
	if key == "" {
		return nil, status.Error(codes.InvalidArgument, "key is required")
	}

	if _, ok := h.writableKeys[key]; !ok {
		return nil, status.Error(codes.PermissionDenied, "key not writable")
	}

	if err := h.ucSetValue.Execute(ctx, usecaseconfig.SetValueInput{
		Key:   key,
		Value: req.GetValue(),
	}); err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "config not found")
		}
		if errors.Is(err, usecaseconfig.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	value, err := h.ucGetValue.Execute(ctx, usecaseconfig.GetValueInput{Key: key})
	if err != nil {
		if errors.Is(err, portscommon.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "config not found")
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &systempb.SetSystemConfigValueResponse{Key: key, Value: value}, nil
}

func (h *SystemHandler) UpsertSystemAlert(ctx context.Context, req *systempb.UpsertSystemAlertRequest) (*systempb.UpsertSystemAlertResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucUpsertAlert.Execute(ctx, usecasealert.UpsertInput{
		AlertType:    req.GetAlertType(),
		Severity:     severityFromProto(req.GetSeverity()),
		Title:        req.GetTitle(),
		Message:      req.GetMessage(),
		Source:       req.GetSource(),
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceId,
	})
	if err != nil {
		return nil, mapAlertError(err)
	}

	return &systempb.UpsertSystemAlertResponse{
		Alert:        alertToProto(out.Alert),
		Deduplicated: out.Deduplicated,
	}, nil
}

func (h *SystemHandler) ListSystemAlerts(ctx context.Context, req *systempb.ListSystemAlertsRequest) (*systempb.ListSystemAlertsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items, err := h.ucListAlerts.Execute(ctx, usecasealert.ListInput{
		Resolved:     req.Resolved,
		Acknowledged: req.Acknowledged,
		Severity:     severityPtrFromProto(req.Severity),
		Source:       req.Source,
		AlertType:    req.AlertType,
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceId,
		Limit:        req.GetLimit(),
		Offset:       req.GetOffset(),
	})
	if err != nil {
		return nil, mapAlertError(err)
	}

	resp := &systempb.ListSystemAlertsResponse{Items: make([]*systempb.SystemAlert, 0, len(items))}
	for _, item := range items {
		resp.Items = append(resp.Items, alertToProto(item))
	}
	return resp, nil
}

func (h *SystemHandler) CountSystemAlerts(ctx context.Context, req *systempb.CountSystemAlertsRequest) (*systempb.CountSystemAlertsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	total, err := h.ucCountAlerts.Execute(ctx, usecasealert.CountInput{
		Resolved:     req.Resolved,
		Acknowledged: req.Acknowledged,
		Severity:     severityPtrFromProto(req.Severity),
		Source:       req.Source,
		AlertType:    req.AlertType,
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceId,
	})
	if err != nil {
		return nil, mapAlertError(err)
	}

	return &systempb.CountSystemAlertsResponse{Total: total}, nil
}

func (h *SystemHandler) AcknowledgeSystemAlert(ctx context.Context, req *systempb.AcknowledgeSystemAlertRequest) (*systempb.AcknowledgeSystemAlertResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucAckAlert.Execute(ctx, usecasealert.AcknowledgeInput{
		AlertID:        req.GetAlertId(),
		AcknowledgedBy: req.AcknowledgedBy,
	})
	if err != nil {
		return nil, mapAlertError(err)
	}

	return &systempb.AcknowledgeSystemAlertResponse{
		Alert:   alertToProto(out.Alert),
		Updated: out.Updated,
	}, nil
}

func (h *SystemHandler) ResolveSystemAlert(ctx context.Context, req *systempb.ResolveSystemAlertRequest) (*systempb.ResolveSystemAlertResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	out, err := h.ucResolve.Execute(ctx, usecasealert.ResolveInput{AlertID: req.GetAlertId()})
	if err != nil {
		return nil, mapAlertError(err)
	}

	return &systempb.ResolveSystemAlertResponse{
		Alert:   alertToProto(out.Alert),
		Updated: out.Updated,
	}, nil
}

func (h *SystemHandler) ListSystemDeviceHealthEvents(ctx context.Context, req *systempb.ListSystemDeviceHealthEventsRequest) (*systempb.ListSystemDeviceHealthEventsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	var (
		startAt *time.Time
		endAt   *time.Time
	)
	if req.StartAt != nil {
		value := req.GetStartAt().AsTime().UTC()
		startAt = &value
	}
	if req.EndAt != nil {
		value := req.GetEndAt().AsTime().UTC()
		endAt = &value
	}

	out, err := h.ucListDeviceHealth.Execute(ctx, usecasedevicehealth.ListInput{
		IncludeAvailability: req.GetIncludeAvailability(),
		ResourceType:        req.GetResourceType(),
		ResourceID:          req.GetResourceId(),
		Severity:            severityPtrFromProto(req.Severity),
		State:               deviceHealthStatePtr(req.State),
		EventType:           deviceHealthEventTypePtr(req.EventType),
		StartAt:             startAt,
		EndAt:               endAt,
		Limit:               req.GetLimit(),
		Offset:              req.GetOffset(),
	})
	if err != nil {
		switch {
		case errors.Is(err, usecasedevicehealth.ErrInvalidInput):
			return nil, status.Error(codes.InvalidArgument, err.Error())
		default:
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	resp := &systempb.ListSystemDeviceHealthEventsResponse{Items: make([]*systempb.SystemDeviceHealthEvent, 0, len(out.Items)), Availability: availabilityToProto(out.Availability)}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, deviceHealthEventToProto(item))
	}
	return resp, nil
}

func mapAlertError(err error) error {
	switch {
	case errors.Is(err, portscommon.ErrNotFound):
		return status.Error(codes.NotFound, "alert not found")
	case errors.Is(err, usecasealert.ErrInvalidInput):
		return status.Error(codes.InvalidArgument, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
