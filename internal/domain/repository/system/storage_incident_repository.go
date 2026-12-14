package system

import (
	"context"
	"errors"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

var ErrStorageIncidentDetailsLimit = errors.New("storage incident details exceed response limit")

type StorageIncidentScope struct {
	ActorID       uint64
	CondominiumID uint64
}

type StorageIncidentList struct {
	Scope           StorageIncidentScope
	IncidentID      uint64
	IncludeResolved bool
	Limit, Offset   uint32
}

type StorageIncidentUpdate struct {
	Scope                StorageIncidentScope
	IncidentID, Revision uint64
	Action               domainsystem.StorageIncidentAction
	Comment              string
	DueAt, MutedUntil    time.Time
}

type StorageIncidentRepository interface {
	ListStorageIncidents(context.Context, StorageIncidentList) ([]domainsystem.StorageIncident, bool, error)
	UpdateStorageIncident(context.Context, StorageIncidentUpdate) (domainsystem.StorageIncident, error)
}
