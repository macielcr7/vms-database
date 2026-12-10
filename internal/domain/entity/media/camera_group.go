package media

import (
	"fmt"
	"strings"
	"time"
)

type CameraGroup struct {
	ID                     uint64
	Name                   string
	OwnerUserID            uint64
	DvrID                  uint64
	RecordingProfileID     uint64
	RecordingRetentionDays uint32
	CameraIDs              []uint64
	SharedWithRole         bool
	SharedRoleID           uint64
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

type CameraGroupParams struct {
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
}

func NewCameraGroupParams(in CameraGroupParams) (CameraGroupParams, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return CameraGroupParams{}, fmt.Errorf("name is required")
	}
	if in.OwnerUserID == 0 {
		return CameraGroupParams{}, fmt.Errorf("owner_user_id is required")
	}
	if in.DvrID == 0 {
		return CameraGroupParams{}, fmt.Errorf("dvr_id is required")
	}
	if len(in.CameraIDs) == 0 {
		return CameraGroupParams{}, fmt.Errorf("camera_ids is required")
	}
	in.CameraIDs = normalizeCameraGroupCameraIDs(in.CameraIDs)
	if len(in.CameraIDs) == 0 {
		return CameraGroupParams{}, fmt.Errorf("camera_ids is required")
	}
	if !in.SharedWithRole {
		in.SharedRoleID = 0
	}
	return in, nil
}

func normalizeCameraGroupCameraIDs(ids []uint64) []uint64 {
	out := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
