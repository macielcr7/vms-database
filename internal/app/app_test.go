package app

import (
	"testing"

	"github.com/macielcr7/vms-database/internal/config"
	"github.com/macielcr7/vms-database/internal/infra/database/mysql"
	"google.golang.org/grpc"
)

func TestNew_RequiresDB(t *testing.T) {
	_, err := New(config.Config{GRPCPort: 50051, MetricsPort: 9101, MySQLDSN: "x"}, nil, grpc.NewServer(), nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}

func TestNew_RequiresServer(t *testing.T) {
	db := &mysql.DB{}
	_, err := New(config.Config{GRPCPort: 50051, MetricsPort: 9101, MySQLDSN: "x"}, db, nil, nil)
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
}
