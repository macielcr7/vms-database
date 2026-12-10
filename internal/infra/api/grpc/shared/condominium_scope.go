package shared

import (
	"fmt"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	commonpb "github.com/macielcr7/vms-proto-go/gen/common"
)

const syndicRoleID uint64 = 4

func ScopedCondominiumID(ctx *commonpb.RequestContext) uint64 {
	if ctx == nil {
		return 0
	}
	return ctx.GetCondominiumId()
}

func ResolveCondominiumScope(ctx *commonpb.RequestContext, requested uint64) (uint64, error) {
	scoped := ScopedCondominiumID(ctx)
	if ctx != nil && ctx.GetRoleId() == syndicRoleID && scoped == 0 {
		return 0, fmt.Errorf("condominium_id is required for syndic scope")
	}
	if scoped == 0 {
		return requested, nil
	}
	if requested == 0 || requested == scoped {
		return scoped, nil
	}
	return 0, fmt.Errorf("condominium_id is outside request scope")
}

func EnsureCondominiumInScope(ctx *commonpb.RequestContext, actual uint64) error {
	scoped := ScopedCondominiumID(ctx)
	if ctx != nil && ctx.GetRoleId() == syndicRoleID && scoped == 0 {
		return portscommon.ErrNotFound
	}
	if scoped == 0 || actual == 0 || actual == scoped {
		return nil
	}
	return portscommon.ErrNotFound
}
