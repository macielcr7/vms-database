package system

import "time"

type DeviceHealthSnapshotRef struct {
	ResourceType string
	ResourceID   uint64
}

type DeviceHealthSnapshot struct {
	ID                      uint64
	ResourceType            string
	ResourceID              uint64
	Name                    string
	Status                  string
	Source                  string
	Manufacturer            *string
	Model                   *string
	SerialNumber            *string
	FirmwareVersion         *string
	DvrID                   *uint64
	Channel                 *uint32
	RecordingEnabled        *bool
	StreamingEnabled        *bool
	ContinuousStreamEnabled *bool
	CapturedAt              time.Time
	LastSignalAt            *time.Time
	Quality                 *VideoQuality
	Storage                 *DeviceStorage
	VideoDegradationOpen    *bool
	ConnectivityAlertOpen   *bool
}
