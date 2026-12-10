package system

import "time"

type EventState string

const (
	EventStateNew          EventState = "new"
	EventStateAcknowledged EventState = "acknowledged"
	EventStateResolved     EventState = "resolved"
)

type Event struct {
	ID             uint64
	AlertID        uint64
	EventType      string
	Severity       AlertSeverity
	Title          string
	Message        string
	Source         string
	ResourceType   *string
	ResourceID     *uint64
	State          EventState
	AcknowledgedBy *uint64
	AcknowledgedAt *time.Time
	ResolvedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type EventAcknowledgement struct {
	ID                   uint64
	EventID              uint64
	AlertID              uint64
	AcknowledgedBy       *uint64
	AcknowledgedUsername *string
	AcknowledgedFullName *string
	AcknowledgedAt       time.Time
	CreatedAt            time.Time
}

func (s EventState) IsValid() bool {
	switch s {
	case EventStateNew, EventStateAcknowledged, EventStateResolved:
		return true
	default:
		return false
	}
}

func EventStateFromAlert(alert Alert) EventState {
	if alert.Resolved {
		return EventStateResolved
	}
	if alert.Acknowledged {
		return EventStateAcknowledged
	}
	return EventStateNew
}
