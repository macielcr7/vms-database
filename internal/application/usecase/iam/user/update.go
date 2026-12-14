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
	UserID            uint64
	PasswordSessionID uint64
	Patch             UpdatePatch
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
	if in.PasswordSessionID != 0 {
		if dp.Password == nil {
			return domainiam.User{}, fmt.Errorf("%w: password is required", ErrInvalidInput)
		}
		current, err := uc.Repo.GetPasswordHashForSession(ctx, in.UserID, in.PasswordSessionID)
		if err != nil {
			return domainiam.User{}, err
		}
		if uc.Hasher.Compare(current, *dp.Password) == nil {
			return domainiam.User{}, fmt.Errorf("%w: choose a different password", ErrInvalidInput)
		}
	}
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
		PasswordSessionID:   in.PasswordSessionID,
		InvalidateSessions:  passwordHash != nil || (dp.ForcePasswordChange != nil && *dp.ForcePasswordChange),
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
