package user

import (
	"context"
	"errors"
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

func TestPasswordPolicyAndSessionRevocation(t *testing.T) {
	var writes int
	uc := UpdateUseCase{
		Repo: fakeUserRepo{updateFn: func(_ context.Context, _ uint64, patch portsiam.UserUpdatePatch) (domainiam.User, error) {
			writes++
			if !patch.InvalidateSessions {
				t.Error("must revoke every previous session")
			}
			if patch.PasswordHash != nil && patch.PasswordSessionID != 42 {
				t.Error("missing session guard on the password write")
			}
			return domainiam.User{}, nil
		}},
		Hasher: fakeHasher{},
	}
	force := true
	if _, err := uc.Execute(context.Background(), UpdateInput{UserID: 7, Patch: UpdatePatch{ForcePasswordChange: &force}}); err != nil {
		t.Fatal(err)
	}
	force = false
	password := "ok"
	input := UpdateInput{UserID: 7, PasswordSessionID: 42, Patch: UpdatePatch{Password: &password, ForcePasswordChange: &force}}
	if _, err := uc.Execute(context.Background(), input); !errors.Is(err, ErrInvalidInput) || writes != 1 {
		t.Fatalf("reused password must not clear the flag: writes=%d err=%v", writes, err)
	}
	password = "different"
	if _, err := uc.Execute(context.Background(), input); err != nil || writes != 2 {
		t.Fatalf("changed password: writes=%d err=%v", writes, err)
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
