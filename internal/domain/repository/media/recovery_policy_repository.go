package media

import (
	"context"
	"time"
)

const (
	RecoveryScopeGlobal      = "global"
	RecoveryScopeCondominium = "condominium"
	RecoveryScopeDVR         = "dvr"
	RecoveryScopeCamera      = "camera"

	RecoveryModeInherit  = "inherit"
	RecoveryModeEnabled  = "enabled"
	RecoveryModeDisabled = "disabled"
)

// RecoveryTarget identifies the requested target and the caller's condominium scope.
// A zero request condominium allows access across condominiums.
type RecoveryTarget struct {
	Scope                string
	TargetID             uint64
	RequestCondominiumID uint64
}

// RecoveryUpdate carries the policy and the ancestry and revision observed by the editor.
type RecoveryUpdate struct {
	RecoveryTarget
	CondominiumID uint64
	DvrID         uint64
	Mode          string
	MaxSeconds    uint32
	Revision      uint64
	UserID        uint64
}

// RecoveryReport describes a policy, its effective settings, and the scoped recovery counts.
type RecoveryReport struct {
	Scope                                       string
	TargetID                                    uint64
	TargetName                                  string
	CondominiumID                               uint64
	DvrID                                       uint64
	Mode                                        string
	MaxSeconds                                  uint32
	Revision                                    uint64
	EffectiveMode                               string
	EffectiveSource                             string
	EffectiveMaxSeconds                         uint32
	RuntimeKnown                                bool
	SchedulerLimit                              uint32
	SchedulerMaxSeconds                         uint32
	Restricted                                  bool
	Allowed                                     bool
	ConversionEnabled                           bool
	Queued                                      uint32
	Running                                     uint32
	Attempts24h                                 uint32
	Recovered24h                                uint32
	Failed24h                                   uint32
	AvgSeconds24h                               uint32
	Available                                   uint32
	CapacityVisible                             bool
	StorageState, LastConclusiveState           string
	StorageObservedAt, LastConclusiveObservedAt time.Time
	RecoveryBlocked, DVRBusy                    bool
}

// RecoveryRepository reads and conditionally updates policies for recording recovery.
type RecoveryRepository interface {
	GetRecovery(context.Context, RecoveryTarget) (RecoveryReport, error)
	SetRecovery(context.Context, RecoveryUpdate) (RecoveryReport, error)
}
