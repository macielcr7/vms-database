package mysql

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

func TestHealthPageUsesOneCursorQueryWithScope(t *testing.T) {
	repo, mock, cleanup := newMockDvrRepository(t)
	defer cleanup()
	mock.ExpectQuery(`(?s)SELECT id, name, manufacturer.*FROM dvrs.*id > \?.*condominium_id.*ORDER BY id ASC LIMIT \?`).WithArgs(uint64(10), uint64(7), uint64(7), 3).WillReturnRows(sqlmock.NewRows([]string{"id", "name", "manufacturer", "model", "firmware_version", "serial_number", "status"}).AddRow(11, "DVR", "hikvision", nil, nil, nil, "active"))
	got, err := repo.ListActiveHealthPage(context.Background(), portscatalog.HealthPage{AfterID: 10, CondominiumID: 7, Limit: 3})
	if err != nil || len(got) != 1 || got[0].ID != 11 {
		t.Fatalf("rows=%+v err=%v", got, err)
	}
}
