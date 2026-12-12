package mysql

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestRepository_FinalizeWebhookDeliveryRetry(t *testing.T) {
	writeErr := errors.New("failed to insert outcome")
	for _, scenario := range []struct {
		name      string
		owned     bool
		wantError error
	}{
		{name: "lost claim", wantError: portscommon.ErrConflict},
		{name: "insert failure rolls back finalization", owned: true, wantError: writeErr},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			repo := New(&mysqldb.DB{DB: db})
			claimedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
			wantRows := int64(0)
			if scenario.owned {
				wantRows = 1
			}

			mock.ExpectBegin()
			mock.ExpectExec(`UPDATE system_webhook_deliveries SET next_attempt_at = NULL, retry_claimed_at = NULL WHERE id = \? AND retry_claimed_at = \? AND retry_claimed_at > UTC_TIMESTAMP\(\) - INTERVAL \? SECOND AND next_attempt_at IS NOT NULL`).
				WithArgs(uint64(7), claimedAt, int64(60)).
				WillReturnResult(sqlmock.NewResult(0, wantRows))
			if scenario.owned {
				mock.ExpectExec(`INSERT INTO system_webhook_deliveries`).WillReturnError(writeErr)
			}
			mock.ExpectRollback()

			_, err = repo.FinalizeWebhookDeliveryRetry(t.Context(), 7, claimedAt, time.Minute, &portssystem.RecordWebhookDeliveryParams{})
			if !errors.Is(err, scenario.wantError) {
				t.Fatalf("FinalizeWebhookDeliveryRetry() error = %v, want %v", err, scenario.wantError)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
