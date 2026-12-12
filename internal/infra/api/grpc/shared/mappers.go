package shared

import (
	"fmt"
	"strings"

	"github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
	corepb "github.com/macielcr7/vms-proto-go/gen/database/core"
)

func MapDvrStatusFromDB(s string) commonpb.DvrStatus {
	switch strings.ToLower(s) {
	case "active":
		return commonpb.DvrStatus_DVR_STATUS_ACTIVE
	case "inactive":
		return commonpb.DvrStatus_DVR_STATUS_INACTIVE
	case "error":
		return commonpb.DvrStatus_DVR_STATUS_ERROR
	case "offline":
		return commonpb.DvrStatus_DVR_STATUS_OFFLINE
	default:
		return commonpb.DvrStatus_DVR_STATUS_UNSPECIFIED
	}
}

func MapDvrStatusToDB(s commonpb.DvrStatus) (string, error) {
	switch s {
	case commonpb.DvrStatus_DVR_STATUS_UNSPECIFIED:
		return "", nil
	case commonpb.DvrStatus_DVR_STATUS_ACTIVE:
		return "active", nil
	case commonpb.DvrStatus_DVR_STATUS_INACTIVE:
		return "inactive", nil
	case commonpb.DvrStatus_DVR_STATUS_ERROR:
		return "error", nil
	case commonpb.DvrStatus_DVR_STATUS_OFFLINE:
		return "offline", nil
	default:
		return "", fmt.Errorf("invalid DvrStatus: %v", s)
	}
}

func MapCameraStatusFromDB(s string) commonpb.CameraStatus {
	switch strings.ToLower(s) {
	case "active":
		return commonpb.CameraStatus_CAMERA_STATUS_ACTIVE
	case "inactive":
		return commonpb.CameraStatus_CAMERA_STATUS_INACTIVE
	case "error":
		return commonpb.CameraStatus_CAMERA_STATUS_ERROR
	case "offline":
		return commonpb.CameraStatus_CAMERA_STATUS_OFFLINE
	default:
		return commonpb.CameraStatus_CAMERA_STATUS_UNSPECIFIED
	}
}

func MapCameraStatusToDB(s commonpb.CameraStatus) (string, error) {
	switch s {
	case commonpb.CameraStatus_CAMERA_STATUS_UNSPECIFIED:
		return "", nil
	case commonpb.CameraStatus_CAMERA_STATUS_ACTIVE:
		return "active", nil
	case commonpb.CameraStatus_CAMERA_STATUS_INACTIVE:
		return "inactive", nil
	case commonpb.CameraStatus_CAMERA_STATUS_ERROR:
		return "error", nil
	case commonpb.CameraStatus_CAMERA_STATUS_OFFLINE:
		return "offline", nil
	default:
		return "", fmt.Errorf("invalid CameraStatus: %v", s)
	}
}

func MapStreamTypeFromDB(s string) commonpb.StreamType {
	switch strings.ToLower(s) {
	case "main":
		return commonpb.StreamType_STREAM_TYPE_MAIN
	case "sub":
		return commonpb.StreamType_STREAM_TYPE_SUB
	default:
		return commonpb.StreamType_STREAM_TYPE_UNSPECIFIED
	}
}

func MapStreamTypeToDB(s commonpb.StreamType) (string, error) {
	switch s {
	case commonpb.StreamType_STREAM_TYPE_UNSPECIFIED:
		return "", nil
	case commonpb.StreamType_STREAM_TYPE_MAIN:
		return "main", nil
	case commonpb.StreamType_STREAM_TYPE_SUB:
		return "sub", nil
	default:
		return "", fmt.Errorf("invalid StreamType: %v", s)
	}
}

func MapCoreDvr(d catalog.Dvr) *corepb.Dvr {
	out := &corepb.Dvr{
		Id:              d.ID,
		Name:            d.Name,
		IpAddress:       d.IPAddress,
		Port:            uint32(d.Port),
		Username:        d.Username,
		Password:        d.Password,
		Manufacturer:    d.Manufacturer,
		Model:           d.Model,
		Status:          MapDvrStatusFromDB(d.Status),
		MaxChannels:     uint32(d.MaxChannels),
		Description:     d.Description,
		FirmwareVersion: d.FirmwareVersion,
		SerialNumber:    d.SerialNumber,
		CreatedAt:       ToTimestamp(d.CreatedAt),
		UpdatedAt:       ToTimestamp(d.UpdatedAt),
		CondominiumId:   d.CondominiumID,
		CondominiumName: d.CondominiumName,
	}
	return out
}

func MapCoreCamera(c catalog.Camera) *corepb.Camera {
	out := &corepb.Camera{
		Id:                      c.ID,
		DvrId:                   c.DvrID,
		Channel:                 uint32(c.Channel),
		Name:                    c.Name,
		StreamType:              MapStreamTypeFromDB(c.StreamType),
		Status:                  MapCameraStatusFromDB(c.Status),
		RecordingEnabled:        c.RecordingEnabled,
		StreamingEnabled:        c.StreamingEnabled,
		ContinuousStreamEnabled: c.ContinuousStreamEnabled,
		Description:             c.Description,
		Model:                   c.Model,
		CreatedAt:               ToTimestamp(c.CreatedAt),
		UpdatedAt:               ToTimestamp(c.UpdatedAt),
		CondominiumId:           c.CondominiumID,
		DvrName:                 c.DvrName,
	}
	return out
}
