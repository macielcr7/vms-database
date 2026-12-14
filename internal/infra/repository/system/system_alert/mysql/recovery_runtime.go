package mysql

import (
	"context"
	"encoding/json"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
)

// RecordRecoveryRuntime publishes one heartbeat per reconciliation, including
// quiet cycles with zero occurrences. No camera IDs leave the database API.
func (r *Repository) RecordRecoveryRuntime(ctx context.Context, policy domain.AutoRecoveryPolicy) error {
	ids, err := json.Marshal(append([]uint64{}, policy.CameraIDs...))
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `INSERT INTO recording_recovery_runtime
 (id,scheduler_limit,max_seconds,camera_ids,observed_at)
 VALUES(1,?,?,?,UTC_TIMESTAMP(6)) AS incoming
 ON DUPLICATE KEY UPDATE scheduler_limit=incoming.scheduler_limit,
 max_seconds=incoming.max_seconds,camera_ids=incoming.camera_ids,observed_at=incoming.observed_at`, policy.Limit, policy.MaxSeconds, string(ids))
	return err
}
