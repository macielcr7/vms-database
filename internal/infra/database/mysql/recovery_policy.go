package mysql

import (
	"context"
	"database/sql"
	"errors"
)

// ResolveRecoveryPolicy reads at most three target keys in the caller's snapshot.
// Match the full ancestry. The scheduler's allowlist and ceiling are applied
// separately, even for an explicitly enabled camera.
func ResolveRecoveryPolicy(ctx context.Context, tx *Tx, condo, dvr, camera uint64) (mode, source string, seconds uint32, err error) {
	err = tx.QueryRowContext(ctx, `SELECT mode,scope,max_seconds
FROM recording_recovery_policies
WHERE mode <> 'inherit' AND condominium_id=? AND target_id>0 AND (
  (scope='camera' AND target_id=? AND dvr_id=?) OR
  (scope='dvr' AND target_id=? AND dvr_id=?) OR
  (scope='condominium' AND target_id=? AND dvr_id=0))
ORDER BY FIELD(scope,'camera','dvr','condominium') LIMIT 1`,
		condo, camera, dvr, dvr, dvr, condo).Scan(&mode, &source, &seconds)
	if errors.Is(err, sql.ErrNoRows) {
		return "enabled", "scheduler", 0, nil
	}
	return
}
