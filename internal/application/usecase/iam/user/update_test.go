package user

import (
	"context"
	"testing"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

func TestUpdateUseCase_Execute_requiresId(t *testing.T) {
	uc := UpdateUseCase{Repo: fakeUserRepo{}, Hasher: fakeHasher{}}
	_, err := uc.Execute(context.Background(), UpdateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestUpdateUseCase_Execute_invalidatesSessionsWhenPasswordChanges(t *testing.T) {
	var gotPatch portsiam.UserUpdatePatch
	password := "new-password"

	uc := UpdateUseCase{
		Repo: fakeUserRepo{
			updateFn: func(_ context.Context, userID uint64, patch portsiam.UserUpdatePatch) (domainiam.User, error) {
				if userID != 9 {
					t.Fatalf("userID=%d want 9", userID)
				}
				gotPatch = patch
				return domainiam.User{ID: userID}, nil
			},
		},
		Hasher: fakeHasher{},
	}

	if _, err := uc.Execute(context.Background(), UpdateInput{
		UserID: 9,
		Patch:  UpdatePatch{Password: &password},
	}); err != nil {
		t.Fatalf("Execute err=%v", err)
	}

	if gotPatch.PasswordHash == nil || *gotPatch.PasswordHash == "" {
		t.Fatalf("expected password hash")
	}
	if !gotPatch.InvalidateSessions {
		t.Fatalf("expected InvalidateSessions=true")
	}
}
