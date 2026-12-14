package system

import (
	"errors"
	"time"
)

var ErrStorageIncidentTransition = errors.New("storage incident action is not allowed in its current state")
var ErrStorageIncidentTime = errors.New("storage incident action has an invalid time")

type StorageIncident struct {
	ID, DVRID, CondominiumID uint64
	DVRName, CondominiumName string
	OpenedAt                 time.Time
	RecoveredAt, ClosedAt    time.Time
	OwnerID                  uint64
	OwnerName                string
	DueAt, MutedUntil        time.Time
	Revision                 uint64
	Members                  []StorageIncidentMember
	Events                   []StorageIncidentEvent
}

type StorageIncidentMember struct {
	AlertID, CameraID  uint64
	Channel            uint32
	CameraName         string
	StartedAt, EndedAt time.Time
}

type StorageIncidentEvent struct {
	ID, ActorID     uint64
	Action, Comment string
	CreatedAt       time.Time
	Notification    bool
}

type StorageIncidentAction string

const (
	StorageIncidentClaim    StorageIncidentAction = "claim"
	StorageIncidentComment  StorageIncidentAction = "comment"
	StorageIncidentDeadline StorageIncidentAction = "deadline"
	StorageIncidentClose    StorageIncidentAction = "close"
	StorageIncidentReopen   StorageIncidentAction = "reopen"
	StorageIncidentMute     StorageIncidentAction = "mute"
	StorageIncidentUnmute   StorageIncidentAction = "unmute"
)

// Apply handles a single incident without changing recorded recovery or membership history.
func (i *StorageIncident) Apply(action StorageIncidentAction, actorID uint64, now, dueAt, mutedUntil time.Time) error {
	switch action {
	case StorageIncidentClaim:
		i.OwnerID = actorID
	case StorageIncidentComment:
	case StorageIncidentDeadline:
		dueAt = dueAt.Truncate(time.Microsecond)
		if !dueAt.After(now) {
			return ErrStorageIncidentTime
		}
		i.DueAt = dueAt
	case StorageIncidentClose:
		if i.RecoveredAt.IsZero() || !i.ClosedAt.IsZero() {
			return ErrStorageIncidentTransition
		}
		i.ClosedAt = now
	case StorageIncidentReopen:
		if i.ClosedAt.IsZero() {
			return ErrStorageIncidentTransition
		}
		i.ClosedAt = time.Time{}
	case StorageIncidentMute:
		mutedUntil = mutedUntil.Truncate(time.Microsecond)
		if !mutedUntil.After(now) || mutedUntil.After(now.Add(7*24*time.Hour)) {
			return ErrStorageIncidentTime
		}
		i.MutedUntil = mutedUntil
	case StorageIncidentUnmute:
		i.MutedUntil = time.Time{}
	default:
		return ErrStorageIncidentTransition
	}
	return nil
}
