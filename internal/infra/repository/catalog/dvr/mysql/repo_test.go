package mysql

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domaincatalog "github.com/macielcr7/vms-database/internal/domain/entity/catalog"
	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func TestManufacturerFilterValues(t *testing.T) {
	tests := []struct {
		name         string
		manufacturer string
		expected     []string
	}{
		{name: "empty", manufacturer: "", expected: nil},
		{name: "hikvision", manufacturer: "hikvision", expected: []string{domaincatalog.DvrManufacturerHikvision}},
		{
			name:         "intelbras alias",
			manufacturer: "intelbras",
			expected: []string{
				domaincatalog.DvrManufacturerDahua,
				manufacturerAliasIntelbras,
				manufacturerAliasDahuaIntelbras,
				manufacturerAliasDahuaIntelbrasAlt,
			},
		},
		{
			name:         "dahua",
			manufacturer: "dahua",
			expected: []string{
				domaincatalog.DvrManufacturerDahua,
				manufacturerAliasIntelbras,
				manufacturerAliasDahuaIntelbras,
				manufacturerAliasDahuaIntelbrasAlt,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := manufacturerFilterValues(tt.manufacturer); !reflect.DeepEqual(got, tt.expected) {
				t.Fatalf("values=%v want %v", got, tt.expected)
			}
		})
	}
}

func TestRepositoryListUsesCondominiumAndQueryArgsInSQLOrder(t *testing.T) {
	repo, mock, cleanup := newMockDvrRepository(t)
	defer cleanup()

	now := time.Date(2026, 4, 27, 19, 57, 21, 0, time.UTC)

	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\).*FROM dvrs`).
		WithArgs("active", "active", uint64(1), uint64(1), "san", "%san%", "%san%", domaincatalog.DvrManufacturerHikvision).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(1)))

	mock.ExpectQuery(`(?s)SELECT d.id, d.name, d.description, d.ip_address, d.port, d.username, d.password, d.manufacturer,.*FROM dvrs d.*LEFT JOIN condominiums`).
		WithArgs("active", "active", uint64(1), uint64(1), "san", "%san%", "%san%", domaincatalog.DvrManufacturerHikvision, 20, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id",
			"name",
			"description",
			"ip_address",
			"port",
			"username",
			"password",
			"manufacturer",
			"model",
			"firmware_version",
			"serial_number",
			"status",
			"max_channels",
			"created_at",
			"updated_at",
			"condominium_id",
			"condominium_name",
		}).AddRow(
			uint64(1),
			"SAN MATHEUS CENTRO",
			nil,
			"10.10.137.230",
			8000,
			"admin",
			nil,
			domaincatalog.DvrManufacturerHikvision,
			nil,
			nil,
			nil,
			"active",
			32,
			now,
			now,
			uint64(1),
			"Condomínio Centro",
		))

	items, total, err := repo.List(context.Background(), portscatalog.DvrListFilter{
		CondominiumID: uint64(1),
		Status:        "active",
		Manufacturer:  domaincatalog.DvrManufacturerHikvision,
		Query:         "san",
	}, portscommon.Pagination{
		Page:    1,
		PerPage: 20,
		Sort:    "id",
		Order:   "desc",
	})
	if err != nil {
		t.Fatalf("List() err=%v", err)
	}
	if total != 1 || len(items) != 1 {
		t.Fatalf("List() total=%d len=%d, want total=1 len=1", total, len(items))
	}
	if items[0].CondominiumID != 1 {
		t.Fatalf("CondominiumID=%d, want 1", items[0].CondominiumID)
	}
	if items[0].CondominiumName != "Condomínio Centro" {
		t.Fatalf("CondominiumName=%q", items[0].CondominiumName)
	}
}

func TestListPreservesDvrsWithoutCondominiums(t *testing.T) {
	repo, mock, cleanup := newMockDvrRepository(t)
	defer cleanup()

	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\).*FROM dvrs`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	rows := sqlmock.NewRows([]string{"id", "name", "description", "ip_address", "port", "username", "password", "manufacturer", "model", "firmware_version", "serial_number", "status", "max_channels", "created_at", "updated_at", "condominium_id", "condominium_name"})
	rows.AddRow(1, "DVR 1", nil, "10.0.0.1", 37777, "admin", nil, "dahua", nil, nil, nil, "active", 32, nil, nil, 7, "Condomínio 7")
	rows.AddRow(2, "DVR 2", nil, "10.0.0.2", 37777, "admin", nil, "dahua", nil, nil, nil, "active", 32, nil, nil, nil, nil)
	mock.ExpectQuery(`(?s)SELECT d.id.*LEFT JOIN condominiums condo ON condo.id = d.condominium_id`).WillReturnRows(rows)

	items, total, err := repo.List(context.Background(), portscatalog.DvrListFilter{}, portscommon.Pagination{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 2 || items[0].CondominiumName != "Condomínio 7" || items[1].CondominiumID != 0 || items[1].CondominiumName != "" {
		t.Fatalf("total=%d items=%+v", total, items)
	}
}

func newMockDvrRepository(t *testing.T) (*Repository, sqlmock.Sqlmock, func()) {
	t.Helper()

	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("sqlmock.New() err=%v", err)
	}

	repo := New(&mysqldb.DB{DB: sqlDB})
	cleanup := func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatalf("unmet sql expectations: %v", err)
		}
		_ = sqlDB.Close()
	}
	return repo, mock, cleanup
}
