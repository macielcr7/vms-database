package system

import (
	"context"
	"errors"
	"testing"

	usecasealert "github.com/macielcr7/vms-database/internal/application/usecase/system/alert"
	usecaseconfig "github.com/macielcr7/vms-database/internal/application/usecase/system/config"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type fakeGetValueExecutor struct {
	value string
	err   error

	gotKey string
}

func (f *fakeGetValueExecutor) Execute(_ context.Context, in usecaseconfig.GetValueInput) (string, error) {
	f.gotKey = in.Key
	return f.value, f.err
}

type fakeSetValueExecutor struct {
	err   error
	key   string
	value string
}

func (f *fakeSetValueExecutor) Execute(_ context.Context, in usecaseconfig.SetValueInput) error {
	f.key = in.Key
	f.value = in.Value
	return f.err
}

func TestSystemHandler_Validations(t *testing.T) {
	h := &SystemHandler{
		allowedKeys:  map[string]struct{}{replayMaxRangeSecondsKey: {}},
		writableKeys: map[string]struct{}{alertSlackMaintenanceCalendarKey: {}},
		ucGetValue:   &fakeGetValueExecutor{},
		ucSetValue:   &fakeSetValueExecutor{},
	}

	_, err := h.GetSystemConfigValue(context.Background(), nil)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}

	_, err = h.GetSystemConfigValue(context.Background(), &systempb.GetSystemConfigValueRequest{Key: ""})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.InvalidArgument)
	}

	_, err = h.GetSystemConfigValue(context.Background(), &systempb.GetSystemConfigValueRequest{Key: "other.key"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.PermissionDenied)
	}

	_, err = h.SetSystemConfigValue(context.Background(), &systempb.SetSystemConfigValueRequest{Key: "other.key"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.PermissionDenied)
	}
}

func TestSystemHandler_NotFoundMapsToGRPCNotFound(t *testing.T) {
	exec := &fakeGetValueExecutor{err: portscommon.ErrNotFound}
	h := &SystemHandler{
		allowedKeys: map[string]struct{}{replayMaxRangeSecondsKey: {}},
		ucGetValue:  exec,
	}

	_, err := h.GetSystemConfigValue(context.Background(), &systempb.GetSystemConfigValueRequest{Key: replayMaxRangeSecondsKey})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code=%v, want %v", status.Code(err), codes.NotFound)
	}
}

func TestSystemHandler_Ok(t *testing.T) {
	exec := &fakeGetValueExecutor{value: "3600"}
	h := &SystemHandler{
		allowedKeys: map[string]struct{}{replayMaxRangeSecondsKey: {}},
		ucGetValue:  exec,
	}

	resp, err := h.GetSystemConfigValue(context.Background(), &systempb.GetSystemConfigValueRequest{Key: " " + replayMaxRangeSecondsKey + " "})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if resp.GetKey() != replayMaxRangeSecondsKey {
		t.Fatalf("key=%q, want %q", resp.GetKey(), replayMaxRangeSecondsKey)
	}
	if resp.GetValue() != "3600" {
		t.Fatalf("value=%q, want %q", resp.GetValue(), "3600")
	}
	if exec.gotKey != replayMaxRangeSecondsKey {
		t.Fatalf("exec.gotKey=%q, want %q", exec.gotKey, replayMaxRangeSecondsKey)
	}
}

func TestSystemHandler_SetSystemConfigValue_Ok(t *testing.T) {
	getExec := &fakeGetValueExecutor{value: "2026-12-25"}
	setExec := &fakeSetValueExecutor{}
	h := &SystemHandler{
		allowedKeys:  map[string]struct{}{alertSlackMaintenanceCalendarKey: {}},
		writableKeys: map[string]struct{}{alertSlackMaintenanceCalendarKey: {}},
		ucGetValue:   getExec,
		ucSetValue:   setExec,
	}

	resp, err := h.SetSystemConfigValue(context.Background(), &systempb.SetSystemConfigValueRequest{
		Key:   " " + alertSlackMaintenanceCalendarKey + " ",
		Value: " 2026-12-25 ",
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if setExec.key != alertSlackMaintenanceCalendarKey || setExec.value != " 2026-12-25 " {
		t.Fatalf("unexpected set input: key=%q value=%q", setExec.key, setExec.value)
	}
	if resp.GetKey() != alertSlackMaintenanceCalendarKey || resp.GetValue() != "2026-12-25" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestNewSystemHandler_AllowsMediaAutoConversionConfig(t *testing.T) {
	h := NewSystemHandler(nil, nil, nil, nil, nil, nil, nil, nil)
	if _, ok := h.allowedKeys[mediaAutoConversionEnabledKey]; !ok {
		t.Fatalf("expected %q to be allowlisted", mediaAutoConversionEnabledKey)
	}
	if _, ok := h.writableKeys[mediaAutoConversionEnabledKey]; !ok {
		t.Fatalf("expected %q to be writable", mediaAutoConversionEnabledKey)
	}
}

func TestNewSystemHandler_AllowsRecordingRetentionConfig(t *testing.T) {
	h := NewSystemHandler(nil, nil, nil, nil, nil, nil, nil, nil)
	if _, ok := h.allowedKeys[recordingRetentionDaysKey]; !ok {
		t.Fatalf("expected %q to be allowlisted", recordingRetentionDaysKey)
	}
	if _, ok := h.writableKeys[recordingRetentionDaysKey]; !ok {
		t.Fatalf("expected %q to be writable", recordingRetentionDaysKey)
	}
}

func TestNewSystemHandler_AllowsRecordingProfilesConfig(t *testing.T) {
	h := NewSystemHandler(nil, nil, nil, nil, nil, nil, nil, nil)
	if _, ok := h.allowedKeys[recordingProfilesKey]; !ok {
		t.Fatalf("expected %q to be allowlisted", recordingProfilesKey)
	}
	if _, ok := h.writableKeys[recordingProfilesKey]; !ok {
		t.Fatalf("expected %q to be writable", recordingProfilesKey)
	}
}

type fakeUpsertAlertExecutor struct {
	out usecasealert.UpsertOutput
	err error
	in  usecasealert.UpsertInput
}

func (f *fakeUpsertAlertExecutor) Execute(_ context.Context, in usecasealert.UpsertInput) (usecasealert.UpsertOutput, error) {
	f.in = in
	return f.out, f.err
}

type fakeListAlertsExecutor struct {
	items []domainsystem.Alert
	err   error
	in    usecasealert.ListInput
}

func (f *fakeListAlertsExecutor) Execute(_ context.Context, in usecasealert.ListInput) ([]domainsystem.Alert, error) {
	f.in = in
	return f.items, f.err
}

type fakeCountAlertsExecutor struct {
	total uint64
	err   error
	in    usecasealert.CountInput
}

func (f *fakeCountAlertsExecutor) Execute(_ context.Context, in usecasealert.CountInput) (uint64, error) {
	f.in = in
	return f.total, f.err
}

type fakeAcknowledgeAlertExecutor struct {
	out usecasealert.AcknowledgeOutput
	err error
}

func (f *fakeAcknowledgeAlertExecutor) Execute(_ context.Context, _ usecasealert.AcknowledgeInput) (usecasealert.AcknowledgeOutput, error) {
	return f.out, f.err
}

type fakeResolveAlertExecutor struct {
	out usecasealert.ResolveOutput
	err error
}

func (f *fakeResolveAlertExecutor) Execute(_ context.Context, _ usecasealert.ResolveInput) (usecasealert.ResolveOutput, error) {
	return f.out, f.err
}

func TestSystemHandler_UpsertSystemAlert_Ok(t *testing.T) {
	exec := &fakeUpsertAlertExecutor{
		out: usecasealert.UpsertOutput{
			Alert: domainsystem.Alert{
				ID:        7,
				AlertType: "CONVERSION_FAILED",
				Severity:  domainsystem.AlertSeverityHigh,
				Title:     "Conversion failed",
				Message:   "retry exhausted",
				Source:    "vms-convert",
			},
			Deduplicated: true,
		},
	}
	h := &SystemHandler{ucUpsertAlert: exec}

	resourceType := "recording"
	resourceID := uint64(10)
	resp, err := h.UpsertSystemAlert(context.Background(), &systempb.UpsertSystemAlertRequest{
		AlertType:    "CONVERSION_FAILED",
		Severity:     systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH,
		Title:        "Conversion failed",
		Message:      "retry exhausted",
		Source:       "vms-convert",
		ResourceType: &resourceType,
		ResourceId:   &resourceID,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if !resp.GetDeduplicated() {
		t.Fatal("deduplicated=false want true")
	}
	if resp.GetAlert().GetId() != 7 {
		t.Fatalf("id=%d want 7", resp.GetAlert().GetId())
	}
	if exec.in.ResourceType == nil || *exec.in.ResourceType != "recording" {
		t.Fatalf("resource_type=%v want recording", exec.in.ResourceType)
	}
}

func TestSystemHandler_AlertNotFoundMapsToGRPCNotFound(t *testing.T) {
	h := &SystemHandler{ucResolve: &fakeResolveAlertExecutor{err: portscommon.ErrNotFound}}
	_, err := h.ResolveSystemAlert(context.Background(), &systempb.ResolveSystemAlertRequest{AlertId: 1})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code=%v want %v", status.Code(err), codes.NotFound)
	}
}

func TestSystemHandler_InvalidAlertInputMapsToInvalidArgument(t *testing.T) {
	h := &SystemHandler{ucAckAlert: &fakeAcknowledgeAlertExecutor{err: errors.Join(usecasealert.ErrInvalidInput, errors.New("alert_id is required"))}}
	_, err := h.AcknowledgeSystemAlert(context.Background(), &systempb.AcknowledgeSystemAlertRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code=%v want %v", status.Code(err), codes.InvalidArgument)
	}
}

func TestSystemHandler_ListSystemAlerts_Ok(t *testing.T) {
	exec := &fakeListAlertsExecutor{items: []domainsystem.Alert{{
		ID:        11,
		AlertType: "MEDIA_MISSING",
		Severity:  domainsystem.AlertSeverityMedium,
		Title:     "Media missing",
		Message:   "file not found",
		Source:    "vms-scheduler",
	}}}
	h := &SystemHandler{
		ucListAlerts: exec,
	}

	severity := systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_MEDIUM
	source := "vms-scheduler"
	alertType := "MEDIA_MISSING"
	resp, err := h.ListSystemAlerts(context.Background(), &systempb.ListSystemAlertsRequest{
		Limit:     10,
		Severity:  &severity,
		Source:    &source,
		AlertType: &alertType,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if len(resp.GetItems()) != 1 {
		t.Fatalf("items=%d want 1", len(resp.GetItems()))
	}
	if resp.GetItems()[0].GetId() != 11 {
		t.Fatalf("id=%d want 11", resp.GetItems()[0].GetId())
	}
	if exec.in.Severity == nil || *exec.in.Severity != domainsystem.AlertSeverityMedium {
		t.Fatalf("severity=%v", exec.in.Severity)
	}
	if exec.in.Source == nil || *exec.in.Source != "vms-scheduler" {
		t.Fatalf("source=%v", exec.in.Source)
	}
	if exec.in.AlertType == nil || *exec.in.AlertType != "MEDIA_MISSING" {
		t.Fatalf("alert_type=%v", exec.in.AlertType)
	}
}

func TestSystemHandler_CountSystemAlerts_Ok(t *testing.T) {
	exec := &fakeCountAlertsExecutor{total: 12}
	resourceType := "camera"
	resourceID := uint64(7)
	severity := systempb.SystemAlertSeverity_SYSTEM_ALERT_SEVERITY_HIGH
	source := "vms-engine"
	alertType := "CAMERA_OFFLINE"
	h := &SystemHandler{ucCountAlerts: exec}

	resp, err := h.CountSystemAlerts(context.Background(), &systempb.CountSystemAlertsRequest{
		ResourceType: &resourceType,
		ResourceId:   &resourceID,
		Severity:     &severity,
		Source:       &source,
		AlertType:    &alertType,
	})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if resp.GetTotal() != 12 {
		t.Fatalf("total=%d want 12", resp.GetTotal())
	}
	if exec.in.ResourceType == nil || *exec.in.ResourceType != "camera" {
		t.Fatalf("resource_type=%v want camera", exec.in.ResourceType)
	}
	if exec.in.Severity == nil || *exec.in.Severity != domainsystem.AlertSeverityHigh {
		t.Fatalf("severity=%v", exec.in.Severity)
	}
	if exec.in.Source == nil || *exec.in.Source != "vms-engine" {
		t.Fatalf("source=%v", exec.in.Source)
	}
	if exec.in.AlertType == nil || *exec.in.AlertType != "CAMERA_OFFLINE" {
		t.Fatalf("alert_type=%v", exec.in.AlertType)
	}
}
