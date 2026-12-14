package mysql

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestActivityCountAppliesLowerBoundOnlyWhenSupplied(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := New(&mysqldb.DB{DB: db})
	const action = "auth.sso.denied"
	since := time.Date(2026, 12, 13, 10, 0, 0, 0, time.FixedZone("BRT", -3*3600))
	mock.ExpectQuery("SELECT COUNT.*FROM user_activity_log.*AND created_at >= [?]$").
		WithArgs(0, 0, action, action, since.UTC()).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("SELECT COUNT.*FROM user_activity_log.*action = [?][)]$").
		WithArgs(0, 0, action, action).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(9))
	for _, tc := range []struct {
		start time.Time
		count uint64
	}{{since, 2}, {time.Time{}, 9}} {
		got, err := repo.CountUserActivityLogs(context.Background(), portsiam.UserActivityLogListFilter{Action: action, CreatedSince: tc.start})
		if err != nil || got != tc.count {
			t.Fatalf("got %d, %v", got, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
