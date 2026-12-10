package system

import (
	"context"
	"errors"

	usecasedevicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (h *SystemHandler) UpsertSystemDeviceHealthSnapshots(ctx context.Context, req *systempb.UpsertSystemDeviceHealthSnapshotsRequest) (*systempb.UpsertSystemDeviceHealthSnapshotsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	items := make([]domainsystem.DeviceHealthSnapshot, 0, len(req.GetItems()))
	for _, item := range req.GetItems() {
		if item == nil {
			continue
		}
		items = append(items, domainsystem.DeviceHealthSnapshot{
			ResourceType:            item.GetResourceType(),
			ResourceID:              item.GetResourceId(),
			Name:                    item.GetName(),
			Status:                  item.GetStatus(),
			Source:                  item.GetSource(),
			Manufacturer:            item.Manufacturer,
			Model:                   item.Model,
			SerialNumber:            item.SerialNumber,
			FirmwareVersion:         item.FirmwareVersion,
			DvrID:                   item.DvrId,
			Channel:                 item.Channel,
			RecordingEnabled:        item.RecordingEnabled,
			StreamingEnabled:        item.StreamingEnabled,
			ContinuousStreamEnabled: item.ContinuousStreamEnabled,
		})
	}

	out, err := h.ucUpsertDeviceHealthSnapshots.Execute(ctx, usecasedevicehealth.UpsertSnapshotsInput{Items: items})
	if err != nil {
		if errors.Is(err, usecasedevicehealth.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	payload := make([]*systempb.SystemDeviceHealthSnapshot, 0, len(out))
	for _, item := range out {
		payload = append(payload, deviceHealthSnapshotToProto(item))
	}
	return &systempb.UpsertSystemDeviceHealthSnapshotsResponse{Items: payload}, nil
}

func deviceHealthSnapshotToProto(item domainsystem.DeviceHealthSnapshot) *systempb.SystemDeviceHealthSnapshot {
	return &systempb.SystemDeviceHealthSnapshot{
		Id:                      item.ID,
		ResourceType:            item.ResourceType,
		ResourceId:              item.ResourceID,
		Name:                    item.Name,
		Status:                  item.Status,
		Source:                  item.Source,
		Manufacturer:            item.Manufacturer,
		Model:                   item.Model,
		SerialNumber:            item.SerialNumber,
		FirmwareVersion:         item.FirmwareVersion,
		DvrId:                   item.DvrID,
		Channel:                 item.Channel,
		RecordingEnabled:        item.RecordingEnabled,
		StreamingEnabled:        item.StreamingEnabled,
		ContinuousStreamEnabled: item.ContinuousStreamEnabled,
		CapturedAt:              timestamppb.New(item.CapturedAt),
	}
}
