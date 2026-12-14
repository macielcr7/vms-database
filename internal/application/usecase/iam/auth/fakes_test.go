package auth

import (
	"context"
	"errors"
	"time"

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
	return errors.New("invalid")
}

type fakeUserRepo struct{}

func (fakeUserRepo) List(ctx context.Context, filter portsiam.UserListFilter, p portscommon.Pagination) ([]domainiam.User, uint64, error) {
	return nil, 0, nil
}
func (fakeUserRepo) Get(ctx context.Context, userID uint64) (domainiam.User, error) {
	return domainiam.User{}, nil
}
func (fakeUserRepo) Create(ctx context.Context, p portsiam.UserCreateParams) (domainiam.User, error) {
	return domainiam.User{}, nil
}
func (fakeUserRepo) Update(ctx context.Context, userID uint64, patch portsiam.UserUpdatePatch) (domainiam.User, error) {
	return domainiam.User{}, nil
}
func (fakeUserRepo) Delete(ctx context.Context, userID uint64) (bool, error) { return true, nil }
func (fakeUserRepo) GetAuthByUsernameOrEmail(ctx context.Context, usernameOrEmail string) (domainiam.UserAuth, error) {
	return domainiam.UserAuth{ID: 1, RoleID: 2, PasswordHash: "hash", Status: domainiam.EntityStatusActive}, nil
}
func (fakeUserRepo) GetPasswordHashForSession(context.Context, uint64, uint64) (string, error) {
	return "hash", nil
}
func (fakeUserRepo) TouchLastLogin(ctx context.Context, userID uint64) error { return nil }

type fakeSessionRepo struct{}

func (fakeSessionRepo) Create(ctx context.Context, userID, authGeneration uint64, refreshTokenHash string, expiresAt time.Time, ipAddress string, userAgent string) (uint64, error) {
	return 1, nil
}
func (fakeSessionRepo) GetByID(ctx context.Context, sessionID uint64) (domainiam.UserSession, error) {
	return domainiam.UserSession{ID: sessionID, UserID: 1, RoleID: 2, IsActive: true, ExpiresAt: time.Now().UTC().Add(1 * time.Hour)}, nil
}
func (fakeSessionRepo) GetByRefreshTokenHash(ctx context.Context, refreshTokenHash string) (domainiam.UserSession, error) {
	return domainiam.UserSession{ID: 1, UserID: 1, RoleID: 2, IsActive: true, ExpiresAt: time.Now().UTC().Add(1 * time.Hour)}, nil
}
func (fakeSessionRepo) RotateRefreshToken(ctx context.Context, sessionID uint64, refreshTokenHash string, expiresAt time.Time) (bool, error) {
	return true, nil
}

func (fakeSessionRepo) RotateRefreshTokenIfCurrent(context.Context, uint64, string, string, time.Time) (bool, error) {
	return true, nil
}
func (fakeSessionRepo) LogoutSession(ctx context.Context, sessionID uint64) (bool, error) {
	return true, nil
}
func (fakeSessionRepo) LogoutUserSessions(ctx context.Context, userID uint64) (uint64, error) {
	return 1, nil
}

type fakeClock struct{}

func (fakeClock) Now() time.Time { return time.Now().UTC() }
