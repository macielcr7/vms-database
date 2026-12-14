package rolepermission

import (
	"context"
	"fmt"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

// A full page stays below the 4 MiB gRPC budget even for 100-character utf8mb4 keys.
const activeKeyPageSize = 1000

// ListActiveKeysOutput is one page of a role's active permission keys.
type ListActiveKeysOutput struct {
	Keys                  []string
	NextAfterPermissionID uint64
}

// ListActiveKeysUseCase looks up the active permission keys granted to a role.
type ListActiveKeysUseCase struct {
	Repo portsiam.RolePermissionRepository
}

// Execute reads the next page in permission ID order.
func (uc ListActiveKeysUseCase) Execute(ctx context.Context, roleID, afterPermissionID uint64) (ListActiveKeysOutput, error) {
	if roleID == 0 {
		return ListActiveKeysOutput{}, fmt.Errorf("%w: role_id is required", ErrInvalidInput)
	}
	if uc.Repo == nil {
		return ListActiveKeysOutput{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	items, err := uc.Repo.ListActiveKeys(ctx, roleID, afterPermissionID, activeKeyPageSize+1)
	if err != nil {
		return ListActiveKeysOutput{}, err
	}

	var out ListActiveKeysOutput
	if len(items) > activeKeyPageSize {
		items = items[:activeKeyPageSize]
		out.NextAfterPermissionID = items[len(items)-1].PermissionID
	}
	out.Keys = make([]string, len(items))
	for i, item := range items {
		out.Keys[i] = item.Key
	}
	return out, nil
}
