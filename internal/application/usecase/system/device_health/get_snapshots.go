package devicehealth

import (
	"context"
	"fmt"
	"strings"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type GetSnapshotsInput struct {
	Refs          []domainsystem.DeviceHealthSnapshotRef
	CondominiumID uint64
}

type GetSnapshotsUseCase struct {
	Repo DeviceHealthSnapshotReader
}

type DeviceHealthSnapshotReader interface {
	GetDeviceHealthSnapshots(ctx context.Context, refs []domainsystem.DeviceHealthSnapshotRef) ([]domainsystem.DeviceHealthSnapshot, error)
}

type scopedDeviceHealthSnapshotReader interface {
	GetDeviceHealthSnapshotsInScope(ctx context.Context, refs []domainsystem.DeviceHealthSnapshotRef, condominiumID uint64) ([]domainsystem.DeviceHealthSnapshot, error)
}

func (uc GetSnapshotsUseCase) Execute(ctx context.Context, in GetSnapshotsInput) ([]domainsystem.DeviceHealthSnapshot, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if len(in.Refs) == 0 {
		return []domainsystem.DeviceHealthSnapshot{}, nil
	}
	if len(in.Refs) > maxSnapshotBatchSize {
		return nil, fmt.Errorf("%w: refs must be <= %d", ErrInvalidInput, maxSnapshotBatchSize)
	}

	refs := make([]domainsystem.DeviceHealthSnapshotRef, 0, len(in.Refs))
	seen := make(map[string]struct{}, len(in.Refs))
	for _, ref := range in.Refs {
		normalized, err := normalizeDeviceHealthSnapshotRef(ref)
		if err != nil {
			return nil, err
		}
		key := normalized.ResourceType + ":" + fmt.Sprintf("%d", normalized.ResourceID)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		refs = append(refs, normalized)
	}

	if in.CondominiumID == 0 {
		return uc.Repo.GetDeviceHealthSnapshots(ctx, refs)
	}
	repo, ok := uc.Repo.(scopedDeviceHealthSnapshotReader)
	if !ok {
		return nil, fmt.Errorf("scoped device health snapshot reader is required")
	}
	return repo.GetDeviceHealthSnapshotsInScope(ctx, refs, in.CondominiumID)
}

func normalizeDeviceHealthSnapshotRef(ref domainsystem.DeviceHealthSnapshotRef) (domainsystem.DeviceHealthSnapshotRef, error) {
	ref.ResourceType = strings.ToLower(strings.TrimSpace(ref.ResourceType))
	if ref.ResourceType != "dvr" && ref.ResourceType != "camera" {
		return domainsystem.DeviceHealthSnapshotRef{}, fmt.Errorf("%w: resource_type is invalid", ErrInvalidInput)
	}
	if ref.ResourceID == 0 {
		return domainsystem.DeviceHealthSnapshotRef{}, fmt.Errorf("%w: resource_id is required", ErrInvalidInput)
	}
	return ref, nil
}
