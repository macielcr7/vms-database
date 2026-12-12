package mysql

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestCompactSnapshotsUseOneSQLStatement(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := New(&mysqldb.DB{DB: db})
	mock.ExpectExec(`(?s)INSERT INTO system_device_health_snapshots.*VALUES \(\?,.*UTC_TIMESTAMP\(\)\),\(\?,.*UTC_TIMESTAMP\(\)\).*ON DUPLICATE KEY UPDATE`).WithArgs("dvr", uint64(1), "DVR", "active", "catalog", nil, nil, nil, nil, nil, nil, nil, nil, nil, "camera", uint64(2), "Cam", "offline", "catalog", nil, nil, nil, nil, nil, nil, nil, nil, nil).WillReturnResult(sqlmock.NewResult(0, 2))
	items := []domainsystem.DeviceHealthSnapshot{{ResourceType: "dvr", ResourceID: 1, Name: "DVR", Status: "active", Source: "catalog"}, {ResourceType: "camera", ResourceID: 2, Name: "Cam", Status: "offline", Source: "catalog"}}
	if err := repo.UpsertDeviceHealthSnapshotsCompact(context.Background(), items); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
