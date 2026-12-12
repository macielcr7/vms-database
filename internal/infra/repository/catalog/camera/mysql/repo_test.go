package mysql

import (
	"context"
	"database/sql/driver"
	"fmt"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestListReturnsDvrNamesWithScopedCameraRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	args := []driver.Value{uint64(0), uint64(0), uint64(9), uint64(9), "", "", false, int32(0), "", "%%"}
	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\).*FROM cameras c.*JOIN dvrs d.*d.condominium_id`).
		WithArgs(args...).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(20))
	rows := sqlmock.NewRows([]string{"id", "dvr_id", "channel", "name", "description", "model", "stream_type", "status", "recording_enabled", "streaming_enabled", "continuous_stream_enabled", "created_at", "updated_at", "condominium_id", "dvr_name"})
	for id := 1; id <= 20; id++ {
		rows.AddRow(id, id+100, id, fmt.Sprintf("Camera %d", id), nil, nil, "main", "active", true, true, false, nil, nil, 9, fmt.Sprintf("DVR %d", id))
	}
	listArgs := append(args, 20, 0)
	mock.ExpectQuery(`(?s)SELECT c.id.*d.name AS dvr_name.*JOIN dvrs d.*d.condominium_id.*ORDER BY c.id ASC`).
		WithArgs(listArgs...).WillReturnRows(rows)

	items, total, err := New(&mysqldb.DB{DB: db}).List(context.Background(), portscatalog.CameraListFilter{CondominiumID: 9}, portscommon.Pagination{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if total != 20 || len(items) != 20 {
		t.Fatalf("total=%d items=%d", total, len(items))
	}
	for i, item := range items {
		if item.DvrName != fmt.Sprintf("DVR %d", i+1) || item.CondominiumID != 9 {
			t.Fatalf("item %d: %+v", i, item)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
