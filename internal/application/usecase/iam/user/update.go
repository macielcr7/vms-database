package user

import (
	"context"
	"fmt"

	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type UpdatePatch struct {
	Username            *string
	Email               *string
	Password            *string
	FullName            *string
	RoleID              *uint64
	CondominiumID       *uint64
	Department          *string
	Phone               *string
	AvatarURL           *string
	Status              *string
	ForcePasswordChange *bool
}

type UpdateInput struct {
	UserID uint64
	Patch  UpdatePatch
}

type UpdateUseCase struct {
	Repo   portsiam.UserRepository
	Hasher portssecurity.PasswordHasher
}

func (uc UpdateUseCase) Execute(ctx context.Context, in UpdateInput) (domainiam.User, error) {
	if uc.Repo == nil {
		return domainiam.User{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Hasher == nil {
		return domainiam.User{}, fmt.Errorf("%w: hasher is required", ErrInvalidInput)
	}
	if in.UserID == 0 {
		return domainiam.User{}, fmt.Errorf("%w: user_id is required", ErrInvalidInput)
	}

	dp := domainiam.UserUpdatePatch{
		Username:            in.Patch.Username,
		Email:               in.Patch.Email,
		Password:            in.Patch.Password,
		FullName:            in.Patch.FullName,
		RoleID:              in.Patch.RoleID,
		CondominiumID:       in.Patch.CondominiumID,
		Department:          in.Patch.Department,
		Phone:               in.Patch.Phone,
		AvatarURL:           in.Patch.AvatarURL,
		Status:              in.Patch.Status,
		ForcePasswordChange: in.Patch.ForcePasswordChange,
	}
	dp.Normalize()
	if err := dp.Validate(); err != nil {
		return domainiam.User{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	var passwordHash *string
	if dp.Password != nil {
		hash, err := uc.Hasher.Hash(*dp.Password)
		if err != nil {
			return domainiam.User{}, err
		}
		passwordHash = &hash
	}

	return uc.Repo.Update(ctx, in.UserID, portsiam.UserUpdatePatch{
		Username:            dp.Username,
		Email:               dp.Email,
		PasswordHash:        passwordHash,
		InvalidateSessions:  passwordHash != nil,
		FullName:            dp.FullName,
		RoleID:              dp.RoleID,
		CondominiumID:       dp.CondominiumID,
		Department:          dp.Department,
		Phone:               dp.Phone,
		AvatarURL:           dp.AvatarURL,
		Status:              dp.Status,
		ForcePasswordChange: dp.ForcePasswordChange,
	})
}
