package system

import (
	"context"
	"errors"

	usecasedevicehealth "github.com/macielcr7/vms-database/internal/application/usecase/system/device_health"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	systempb "github.com/macielcr7/vms-proto-go/gen/database/system"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (h *SystemHandler) UpsertSystemDeviceHealthSnapshots(ctx context.Context, req *systempb.UpsertSystemDeviceHealthSnapshotsRequest) (*systempb.UpsertSystemDeviceHealthSnapshotsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	if req.GetCompact() && (len(req.GetItems()) > 500 || proto.Size(req) > 128*1024) {
		return nil, status.Error(codes.InvalidArgument, "compact snapshot batch exceeds item or byte limit")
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

	out, err := h.ucUpsertDeviceHealthSnapshots.Execute(ctx, usecasedevicehealth.UpsertSnapshotsInput{Items: items, Compact: req.GetCompact()})
	if err != nil {
		if errors.Is(err, usecasedevicehealth.ErrInvalidInput) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	if req.GetCompact() {
		return &systempb.UpsertSystemDeviceHealthSnapshotsResponse{Compact: true}, nil
	}
	payload := make([]*systempb.SystemDeviceHealthSnapshot, 0, len(out))
	for _, item := range out {
		item.Storage = nil
		payload = append(payload, deviceHealthSnapshotToProto(item))
	}
	return &systempb.UpsertSystemDeviceHealthSnapshotsResponse{Items: payload}, nil
}

func deviceHealthSnapshotToProto(item domainsystem.DeviceHealthSnapshot) *systempb.SystemDeviceHealthSnapshot {
	out := &systempb.SystemDeviceHealthSnapshot{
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
		VideoDegradationOpen:    item.VideoDegradationOpen,
		ConnectivityAlertOpen:   item.ConnectivityAlertOpen,
	}
	if item.LastSignalAt != nil {
		out.LastSignalAt = timestamppb.New(*item.LastSignalAt)
	}
	if q := item.Quality; q != nil {
		out.Quality = &systempb.VideoQuality{
			State: q.State, Profile: q.Profile, Mode: q.Mode, Fps: q.FPS,
			BitrateKbps: q.BitrateKbps, DroppedPackets: q.DroppedPackets, WindowMs: q.WindowMS,
			ObservedAt: timestamppb.New(q.ObservedAt),
		}
	}
	if storage := item.Storage; item.ResourceType == "dvr" && storage != nil {
		out.Storage = &systempb.DeviceStorage{
			State: storage.State, DiskCount: storage.DiskCount, FailedDisks: storage.FailedDisks,
			ObservedAt: timestamppb.New(storage.ObservedAt), LastConclusiveState: storage.LastConclusiveState, RecoveryBlocked: &storage.RecoveryBlocked,
		}
		if !storage.LastConclusiveObservedAt.IsZero() {
			out.Storage.LastConclusiveObservedAt = timestamppb.New(storage.LastConclusiveObservedAt)
		}
	}
	return out
}
