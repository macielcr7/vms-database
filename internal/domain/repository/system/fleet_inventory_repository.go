package system

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

type FleetInventoryFilter struct {
	CondominiumID                          uint64
	DeviceType, Status, Query              string
	AttentionOnly, OfflineFirst, WithAlert bool
	LastAlertSeverity, LastAlertState      string
	Limit                                  uint32
	Offset, AfterID                        uint64
	AfterStatus                            string
	SkipTotal                              bool
}

type FleetInventoryItem struct {
	Catalog        domainsystem.DeviceHealthSnapshot
	UpdatedAt      time.Time
	LastAlert      *domainsystem.Alert
	LatestSnapshot *domainsystem.DeviceHealthSnapshot
}

type FleetInventoryRepository interface {
	ListFleetInventory(context.Context, FleetInventoryFilter) ([]FleetInventoryItem, uint64, error)
}
