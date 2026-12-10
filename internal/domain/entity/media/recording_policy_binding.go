package media

import (
	"fmt"
	"strings"
	"time"
)

const (
	RecordingPolicyBindingScopeCameraGroup = "camera_group"
	RecordingPolicyBindingScopeCamera      = "camera"
	RecordingPolicyBindingScopeSchedule    = "recording_schedule"
)

type RecordingPolicyBinding struct {
	ID                uint64
	ScopeKind         string
	ScopeID           uint64
	RecordingPolicyID uint64
	RetentionDays     uint32
	CreatedBy         uint64
	UpdatedBy         uint64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type RecordingPolicyBindingParams struct {
	ScopeKind         string
	ScopeID           uint64
	RecordingPolicyID uint64
	RetentionDays     uint32
	CreatedBy         uint64
	UpdatedBy         uint64
}

type RecordingPolicyBindingListFilter struct {
	ScopeKind string
	ScopeIDs  []uint64
}

func NewRecordingPolicyBindingParams(in RecordingPolicyBindingParams) (RecordingPolicyBindingParams, error) {
	in.ScopeKind = strings.ToLower(strings.TrimSpace(in.ScopeKind))

	switch in.ScopeKind {
	case RecordingPolicyBindingScopeCameraGroup, RecordingPolicyBindingScopeCamera, RecordingPolicyBindingScopeSchedule:
	default:
		return RecordingPolicyBindingParams{}, fmt.Errorf("scope_kind is invalid")
	}
	if in.ScopeID == 0 {
		return RecordingPolicyBindingParams{}, fmt.Errorf("scope_id is required")
	}
	if in.RecordingPolicyID == 0 && in.RetentionDays == 0 {
		return RecordingPolicyBindingParams{}, fmt.Errorf("recording_policy_id or retention_days is required")
	}
	if in.RetentionDays > 3650 {
		return RecordingPolicyBindingParams{}, fmt.Errorf("retention_days is invalid")
	}

	return in, nil
}

func NewRecordingPolicyBindingListFilter(in RecordingPolicyBindingListFilter) (RecordingPolicyBindingListFilter, error) {
	in.ScopeKind = strings.ToLower(strings.TrimSpace(in.ScopeKind))
	switch in.ScopeKind {
	case RecordingPolicyBindingScopeCameraGroup, RecordingPolicyBindingScopeCamera, RecordingPolicyBindingScopeSchedule:
	default:
		return RecordingPolicyBindingListFilter{}, fmt.Errorf("scope_kind is invalid")
	}

	out := make([]uint64, 0, len(in.ScopeIDs))
	seen := make(map[uint64]struct{}, len(in.ScopeIDs))
	for _, scopeID := range in.ScopeIDs {
		if scopeID == 0 {
			continue
		}
		if _, ok := seen[scopeID]; ok {
			continue
		}
		seen[scopeID] = struct{}{}
		out = append(out, scopeID)
	}
	in.ScopeIDs = out
	return in, nil
}
