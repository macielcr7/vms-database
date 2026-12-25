package mysql

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domainsystem "github.com/macielcr7/vms-database/internal/domain/entity/system"
	mysqldb "github.com/macielcr7/vms-database/internal/infra/database/mysql"
)

func newVideoReceptionMockRepository(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(&mysqldb.DB{DB: db}), mock
}

func TestListVideoReceptionReturnsNoRowsOutsideCondominium(t *testing.T) {
	repo, mock := newVideoReceptionMockRepository(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT c.id").WithArgs(uint64(41), uint64(9), uint64(9)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	_, err := repo.ListVideoReception(context.Background(), 41, 9, 7)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestListVideoReceptionAllowsGlobalCondominiumAndMapsBuckets(t *testing.T) {
	repo, mock := newVideoReceptionMockRepository(t)
	now := time.Date(2026, 12, 14, 12, 34, 56, 123000000, time.UTC)
	hour := time.Date(2026, 12, 14, 11, 0, 0, 0, time.UTC)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT c.id").WithArgs(uint64(41), uint64(0), uint64(0)).WillReturnRows(
		sqlmock.NewRows([]string{"id"}).AddRow(uint64(41)),
	)
	mock.ExpectQuery("SELECT UTC_TIMESTAMP\\(6\\)").WillReturnRows(
		sqlmock.NewRows([]string{"now"}).AddRow(now),
	)
	mock.ExpectQuery("SELECT h.hour_start").WithArgs(
		uint64(41), uint64(0), uint64(0), time.Date(2026, 12, 13, 13, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
	).WillReturnRows(sqlmock.NewRows([]string{
		"hour_start", "profile", "window_count", "received_packets", "lost_packets", "loss_windows", "last_observed_at",
	}).AddRow(hour, "main", uint64(12), uint64(18400), uint64(920), uint64(4), now))
	mock.ExpectQuery("SELECT EXISTS").WithArgs(
		domainsystem.WebRTCPacketLoss, domainsystem.ReceptionSource, uint64(41), uint64(0), uint64(0),
	).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectCommit()

	history, err := repo.ListVideoReception(context.Background(), 41, 0, 1)
	if err != nil {
		t.Fatalf("ListVideoReception returned error: %v", err)
	}
	if history.AlertOpen || len(history.Items) != 1 {
		t.Fatalf("unexpected history: %+v", history)
	}
	item := history.Items[0]
	if item.Profile != "main" || item.Windows != 12 || item.Received != 18400 || item.Lost != 920 || item.LossWindows != 4 {
		t.Fatalf("unexpected bucket: %+v", item)
	}
	if !item.HourStart.Equal(hour) || !item.LastObservedAt.Equal(now) {
		t.Fatalf("unexpected bucket timestamps: %+v", item)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
