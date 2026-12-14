package storage_incident

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

var ErrInvalidInput = errors.New("invalid storage incident input")
var ErrUnavailable = errors.New("storage incidents unavailable")

type UseCase struct {
	Repo portssystem.StorageIncidentRepository
}

func (uc UseCase) List(ctx context.Context, in portssystem.StorageIncidentList) ([]domainsystem.StorageIncident, bool, error) {
	if uc.Repo == nil {
		return nil, false, ErrUnavailable
	}
	if in.Scope.ActorID == 0 {
		return nil, false, portscommon.ErrForbidden
	}
	if in.Limit == 0 {
		in.Limit = 10
	}
	if in.Limit > 20 {
		return nil, false, fmt.Errorf("%w: limit must be at most 20", ErrInvalidInput)
	}
	return uc.Repo.ListStorageIncidents(ctx, in)
}

func (uc UseCase) Update(ctx context.Context, in portssystem.StorageIncidentUpdate) (domainsystem.StorageIncident, error) {
	var empty domainsystem.StorageIncident
	if uc.Repo == nil {
		return empty, ErrUnavailable
	}
	if in.Scope.ActorID == 0 {
		return empty, portscommon.ErrForbidden
	}
	if in.IncidentID == 0 || in.Revision == 0 {
		return empty, fmt.Errorf("%w: incident_id and revision are required", ErrInvalidInput)
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if !utf8.ValidString(in.Comment) || utf8.RuneCountInString(in.Comment) > 500 {
		return empty, fmt.Errorf("%w: comment must be at most 500 characters", ErrInvalidInput)
	}
	switch in.Action {
	case domainsystem.StorageIncidentComment:
		if in.Comment == "" {
			return empty, fmt.Errorf("%w: comment is required", ErrInvalidInput)
		}
	case domainsystem.StorageIncidentClaim, domainsystem.StorageIncidentDeadline, domainsystem.StorageIncidentClose,
		domainsystem.StorageIncidentReopen, domainsystem.StorageIncidentMute, domainsystem.StorageIncidentUnmute:
	default:
		return empty, fmt.Errorf("%w: unknown action", ErrInvalidInput)
	}
	if (in.Action == domainsystem.StorageIncidentDeadline) == in.DueAt.IsZero() {
		return empty, fmt.Errorf("%w: due_at is required only for deadline", ErrInvalidInput)
	}
	if (in.Action == domainsystem.StorageIncidentMute) == in.MutedUntil.IsZero() {
		return empty, fmt.Errorf("%w: muted_until is required only for mute", ErrInvalidInput)
	}
	return uc.Repo.UpdateStorageIncident(ctx, in)
}
