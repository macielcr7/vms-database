package system

import "time"

const (
	StorageHealthy     = "healthy"
	StorageDegraded    = "degraded"
	StorageUnavailable = "unavailable"
	StorageMissing     = "missing"
	StorageUnknown     = "unknown"
	MaxStorageDisks    = 256
	MaxStorageChannels = 256
	MaxStorageChannel  = 65535
)

// DeviceStorage describes the storage health observed on a recorder.
type DeviceStorage struct {
	State                    string
	DiskCount                uint32
	FailedDisks              uint32
	ObservedAt               time.Time
	LastConclusiveState      string
	LastConclusiveObservedAt time.Time
	RecoveryBlocked          bool
}

// IsValid checks the storage state and its disk counters.
func (s DeviceStorage) IsValid() bool {
	if s.DiskCount > MaxStorageDisks || s.FailedDisks > s.DiskCount {
		return false
	}
	switch s.State {
	case StorageHealthy:
		return s.DiskCount > 0 && s.FailedDisks == 0
	case StorageDegraded, StorageUnavailable:
		return s.DiskCount > 0 && s.FailedDisks > 0
	case StorageMissing:
		return s.DiskCount == 0
	case StorageUnknown:
		return true
	default:
		return false
	}
}

// StorageChannel describes the recording state reported for one DVR channel.
type StorageChannel struct {
	Channel   uint32
	Recording bool
	Expected  bool
}
