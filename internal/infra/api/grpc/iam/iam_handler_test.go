package iam

import (
	"testing"

	iamdomain "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

func TestIamStatusMappings(t *testing.T) {
	db, err := mapEntityStatusToDB(iampb.EntityStatus_ENTITY_STATUS_ACTIVE)
	if err != nil || db != "active" {
		t.Fatalf("mapEntityStatusToDB(active)=%q err=%v", db, err)
	}

	if got := mapEntityStatusFromDB(iamdomain.EntityStatusActive); got != iampb.EntityStatus_ENTITY_STATUS_ACTIVE {
		t.Fatalf("mapEntityStatusFromDB(active)=%v", got)
	}

	db, err = mapEntityStatusToDB(iampb.EntityStatus_ENTITY_STATUS_UNSPECIFIED)
	if err != nil || db != "" {
		t.Fatalf("mapEntityStatusToDB(unspecified)=%q err=%v", db, err)
	}
}
