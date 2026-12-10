package media

import (
	"fmt"
	"strings"
	"time"
)

type LiveWallGridPreset string

const (
	LiveWallGridPresetAuto LiveWallGridPreset = "auto"
	LiveWallGridPreset1x1  LiveWallGridPreset = "1x1"
	LiveWallGridPreset2x2  LiveWallGridPreset = "2x2"
	LiveWallGridPreset3x3  LiveWallGridPreset = "3x3"
	LiveWallGridPreset4x4  LiveWallGridPreset = "4x4"
)

type LiveWallLayout struct {
	ID             uint64
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	GridPreset     LiveWallGridPreset
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type LiveWallLayoutParams struct {
	Name           string
	OwnerUserID    uint64
	DvrID          uint64
	GridPreset     string
	CameraIDs      []uint64
	SharedWithRole bool
	SharedRoleID   uint64
}

func NewLiveWallLayoutParams(in LiveWallLayoutParams) (LiveWallLayoutParams, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return LiveWallLayoutParams{}, fmt.Errorf("name is required")
	}
	if in.OwnerUserID == 0 {
		return LiveWallLayoutParams{}, fmt.Errorf("owner_user_id is required")
	}
	if in.DvrID == 0 {
		return LiveWallLayoutParams{}, fmt.Errorf("dvr_id is required")
	}
	preset, err := normalizeLiveWallGridPreset(in.GridPreset)
	if err != nil {
		return LiveWallLayoutParams{}, err
	}
	in.GridPreset = string(preset)
	if len(in.CameraIDs) == 0 {
		return LiveWallLayoutParams{}, fmt.Errorf("camera_ids is required")
	}
	in.CameraIDs = normalizeLiveWallCameraIDs(in.CameraIDs)
	if len(in.CameraIDs) == 0 {
		return LiveWallLayoutParams{}, fmt.Errorf("camera_ids is required")
	}
	if !in.SharedWithRole {
		in.SharedRoleID = 0
	}
	return in, nil
}

func normalizeLiveWallGridPreset(raw string) (LiveWallGridPreset, error) {
	switch LiveWallGridPreset(strings.TrimSpace(raw)) {
	case LiveWallGridPresetAuto:
		return LiveWallGridPresetAuto, nil
	case LiveWallGridPreset1x1:
		return LiveWallGridPreset1x1, nil
	case LiveWallGridPreset2x2:
		return LiveWallGridPreset2x2, nil
	case LiveWallGridPreset3x3:
		return LiveWallGridPreset3x3, nil
	case LiveWallGridPreset4x4:
		return LiveWallGridPreset4x4, nil
	default:
		return "", fmt.Errorf("grid_preset is invalid")
	}
}

func normalizeLiveWallCameraIDs(ids []uint64) []uint64 {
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
