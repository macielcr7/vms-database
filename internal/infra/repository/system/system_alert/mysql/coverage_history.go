package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	domain "github.com/macielcr7/vms-database/internal/domain/entity/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

// The occurrence is already locked. Repeated polling must not grow history.
// A manual alert closure never reaches this method.
func (run occurrence) observe(ctx context.Context, tx *mysqldb.Tx, state string, gaps []domain.CoverageGap) error {
	if gaps == nil {
		gaps = []domain.CoverageGap{}
	}
	data, err := json.Marshal(gaps)
	if err != nil {
		return err
	}
	if run.alertID.Valid {
		var same bool
		err = tx.QueryRowContext(ctx, `SELECT state=? AND gaps=CAST(? AS JSON)
 FROM recording_coverage_history WHERE schedule_id=? AND scheduled_start=? ORDER BY id DESC LIMIT 1`,
			state, string(data), run.schedule, run.start).Scan(&same)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if same {
			return nil
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO recording_coverage_history
 (schedule_id,scheduled_start,observed_at,state,gaps) VALUES(?,?,UTC_TIMESTAMP(6),?,?)`, run.schedule, run.start, state, string(data))
	return err
}
