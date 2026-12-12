package devicehealth

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

const maxSnapshotBatchSize = 500

type UpsertSnapshotsInput struct {
	Items   []domainsystem.DeviceHealthSnapshot
	Compact bool
}

type UpsertSnapshotsUseCase struct {
	Repo portssystem.SystemDeviceHealthSnapshotRepository
}

func (uc UpsertSnapshotsUseCase) Execute(ctx context.Context, in UpsertSnapshotsInput) ([]domainsystem.DeviceHealthSnapshot, error) {
	if uc.Repo == nil {
		return nil, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if len(in.Items) == 0 {
		return []domainsystem.DeviceHealthSnapshot{}, nil
	}
	if len(in.Items) > maxSnapshotBatchSize {
		return nil, fmt.Errorf("%w: items must be <= %d", ErrInvalidInput, maxSnapshotBatchSize)
	}

	items := make([]domainsystem.DeviceHealthSnapshot, 0, len(in.Items))
	for _, item := range in.Items {
		normalized, err := normalizeDeviceHealthSnapshot(item)
		if err != nil {
			return nil, err
		}
		items = append(items, normalized)
	}

	if in.Compact {
		bulk, ok := uc.Repo.(portssystem.SystemDeviceHealthSnapshotBulkRepository)
		if !ok {
			return nil, fmt.Errorf("compact snapshot writes are not supported")
		}
		if err := bulk.UpsertDeviceHealthSnapshotsCompact(ctx, items); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return uc.Repo.UpsertDeviceHealthSnapshots(ctx, items)
}

func normalizeDeviceHealthSnapshot(item domainsystem.DeviceHealthSnapshot) (domainsystem.DeviceHealthSnapshot, error) {
	item.ResourceType = strings.ToLower(strings.TrimSpace(item.ResourceType))
	item.Name = strings.TrimSpace(item.Name)
	item.Status = strings.ToLower(strings.TrimSpace(item.Status))
	item.Source = strings.ToLower(strings.TrimSpace(item.Source))
	item.Manufacturer = trimOptionalString(item.Manufacturer)
	item.Model = trimOptionalString(item.Model)
	item.SerialNumber = trimOptionalString(item.SerialNumber)
	item.FirmwareVersion = trimOptionalString(item.FirmwareVersion)

	if item.ResourceType != "dvr" && item.ResourceType != "camera" {
		return domainsystem.DeviceHealthSnapshot{}, fmt.Errorf("%w: resource_type is invalid", ErrInvalidInput)
	}
	if utf8.RuneCountInString(item.Name) > 150 || exceedsOptionalSnapshotLength(item.Manufacturer, 100) || exceedsOptionalSnapshotLength(item.Model, 100) || exceedsOptionalSnapshotLength(item.SerialNumber, 100) || exceedsOptionalSnapshotLength(item.FirmwareVersion, 100) {
		return domainsystem.DeviceHealthSnapshot{}, fmt.Errorf("%w: snapshot field exceeds database length", ErrInvalidInput)
	}
	if item.ResourceID == 0 {
		return domainsystem.DeviceHealthSnapshot{}, fmt.Errorf("%w: resource_id is required", ErrInvalidInput)
	}
	if item.Name == "" {
		return domainsystem.DeviceHealthSnapshot{}, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	switch item.Status {
	case "active", "inactive", "error", "offline":
	default:
		return domainsystem.DeviceHealthSnapshot{}, fmt.Errorf("%w: status is invalid", ErrInvalidInput)
	}
	switch item.Source {
	case "catalog", "engine":
	default:
		return domainsystem.DeviceHealthSnapshot{}, fmt.Errorf("%w: source is invalid", ErrInvalidInput)
	}
	if item.DvrID != nil && *item.DvrID == 0 {
		return domainsystem.DeviceHealthSnapshot{}, fmt.Errorf("%w: dvr_id is invalid", ErrInvalidInput)
	}

	return item, nil
}

func trimOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func exceedsOptionalSnapshotLength(value *string, max int) bool {
	return value != nil && utf8.RuneCountInString(*value) > max
}
