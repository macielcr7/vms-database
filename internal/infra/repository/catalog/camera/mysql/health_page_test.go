package mysql

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestCameraHealthPageUsesOneGroupedCursorQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := New(&mysqldb.DB{DB: db})
	mock.ExpectQuery(`(?s)FROM cameras c JOIN dvrs d.*c.dvr_id IN \(\?,\?\).*c.id > \?.*ORDER BY c.id ASC LIMIT \?`).WithArgs(uint64(3), uint64(9), uint64(20), uint64(7), uint64(7), 4).WillReturnRows(sqlmock.NewRows([]string{"id", "dvr_id", "channel", "name", "model", "status", "recording_enabled", "streaming_enabled", "continuous_stream_enabled"}).AddRow(21, 9, 1, "Camera", nil, "active", true, false, false))
	got, err := repo.ListHealthPage(context.Background(), []uint64{3, 9}, portscatalog.HealthPage{AfterID: 20, CondominiumID: 7, Limit: 4})
	if err != nil || len(got) != 1 || got[0].DvrID != 9 {
		t.Fatalf("rows=%+v err=%v", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
