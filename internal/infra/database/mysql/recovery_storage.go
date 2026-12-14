package mysql

import "context"

// RecoveryStorageBlocked reads the current committed observation, including
// when the caller's consistent snapshot predates a storage report. Catalog
// edits never prove that storage is usable again. Only a conclusive report
// for this DVR can release the block. The health row fences concurrent reports.
func RecoveryStorageBlocked(ctx context.Context, tx *Tx, dvrID uint64) (bool, error) {
	var blocked bool
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(
 h.last_conclusive_state IN ('missing','unavailable'), FALSE)
FROM dvrs d LEFT JOIN dvr_storage_health h ON h.dvr_id=d.id
WHERE d.id=? FOR SHARE`, dvrID).Scan(&blocked)
	return blocked, err
}
