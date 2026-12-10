package system

import "time"

type DeviceHealthEventType string

const (
	DeviceHealthEventTypeOpened       DeviceHealthEventType = "opened"
	DeviceHealthEventTypeRepeated     DeviceHealthEventType = "repeated"
	DeviceHealthEventTypeAcknowledged DeviceHealthEventType = "acknowledged"
	DeviceHealthEventTypeResolved     DeviceHealthEventType = "resolved"
)

type DeviceHealthEventState string

const (
	DeviceHealthEventStateOpen         DeviceHealthEventState = "open"
	DeviceHealthEventStateAcknowledged DeviceHealthEventState = "acknowledged"
	DeviceHealthEventStateResolved     DeviceHealthEventState = "resolved"
)

type DeviceHealthEvent struct {
	ID                uint64
	AlertID           uint64
	AlertType         string
	EventType         DeviceHealthEventType
	State             DeviceHealthEventState
	Severity          AlertSeverity
	Title             string
	Message           string
	Source            string
	ResourceType      string
	ResourceID        uint64
	AcknowledgedBy    *uint64
	AlertAcknowledged bool
	AlertResolved     bool
	OccurredAt        time.Time
}

func (t DeviceHealthEventType) IsValid() bool {
	switch t {
	case DeviceHealthEventTypeOpened, DeviceHealthEventTypeRepeated, DeviceHealthEventTypeAcknowledged, DeviceHealthEventTypeResolved:
		return true
	default:
		return false
	}
}

func (s DeviceHealthEventState) IsValid() bool {
	switch s {
	case DeviceHealthEventStateOpen, DeviceHealthEventStateAcknowledged, DeviceHealthEventStateResolved:
		return true
	default:
		return false
	}
}

func DeviceHealthEventStateFromAlert(alert Alert) DeviceHealthEventState {
	if alert.Resolved {
		return DeviceHealthEventStateResolved
	}
	if alert.Acknowledged {
		return DeviceHealthEventStateAcknowledged
	}
	return DeviceHealthEventStateOpen
}
