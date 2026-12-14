package user

import (
	"context"
	"errors"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type fakeHasher struct{}

func (fakeHasher) Hash(password string) (string, error) { return "hash", nil }
func (fakeHasher) Compare(hash string, password string) error {
	if password == "ok" {
		return nil
	}
	return errors.New("no")
}

type fakeUserRepo struct {
	updateFn func(ctx context.Context, userID uint64, patch portsiam.UserUpdatePatch) (domainiam.User, error)
}

func (fakeUserRepo) List(ctx context.Context, filter portsiam.UserListFilter, p portscommon.Pagination) ([]domainiam.User, uint64, error) {
	return nil, 0, nil
}
func (fakeUserRepo) Get(ctx context.Context, userID uint64) (domainiam.User, error) {
	return domainiam.User{}, nil
}
func (fakeUserRepo) Create(ctx context.Context, p portsiam.UserCreateParams) (domainiam.User, error) {
	return domainiam.User{}, nil
}
func (f fakeUserRepo) Update(ctx context.Context, userID uint64, patch portsiam.UserUpdatePatch) (domainiam.User, error) {
	if f.updateFn != nil {
		return f.updateFn(ctx, userID, patch)
	}
	return domainiam.User{}, nil
}
func (fakeUserRepo) Delete(ctx context.Context, userID uint64) (bool, error) { return true, nil }
func (fakeUserRepo) GetAuthByUsernameOrEmail(ctx context.Context, usernameOrEmail string) (domainiam.UserAuth, error) {
	return domainiam.UserAuth{}, nil
}
func (fakeUserRepo) GetPasswordHashForSession(context.Context, uint64, uint64) (string, error) {
	return "hash", nil
}
func (fakeUserRepo) TouchLastLogin(ctx context.Context, userID uint64) error { return nil }
