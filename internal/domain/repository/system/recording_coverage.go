package system

import (
	"context"
	"time"

	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

// CoverageChange represents a single committed occurrence. An empty result
// means no unlocked work was due according to the database clock.
type CoverageChange struct {
	Checked, Deferred                   bool
	RecoveryRequested, RecoveryDeferred bool
	Opened, Resolved                    *domainsystem.Alert
}

type RecordingCoverageRepository interface {
	RecordRecoveryRuntime(context.Context, domainsystem.AutoRecoveryPolicy) error
	CheckNextRecordingCoverage(context.Context, time.Duration, domainsystem.AutoRecoveryPolicy) (CoverageChange, error)
}
