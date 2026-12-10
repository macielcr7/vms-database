package user

import (
	"context"
	"fmt"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
	portssecurity "github.com/macielcr7/vms-database/internal/application/port/security"
)

type CreateInput struct {
	Username string
	Email    string
	Password string
	FullName string
	RoleID   uint64

	CondominiumID       uint64
	Department          string
	Phone               string
	AvatarURL           string
	Status              string
	ForcePasswordChange bool
}

type CreateUseCase struct {
	Repo   portsiam.UserRepository
	Hasher portssecurity.PasswordHasher
}

func (uc CreateUseCase) Execute(ctx context.Context, in CreateInput) (domainiam.User, error) {
	if uc.Repo == nil {
		return domainiam.User{}, fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	if uc.Hasher == nil {
		return domainiam.User{}, fmt.Errorf("%w: hasher is required", ErrInvalidInput)
	}

	u, err := domainiam.NewUser(domainiam.NewUserParams{
		Username:            in.Username,
		Email:               in.Email,
		Password:            in.Password,
		FullName:            in.FullName,
		RoleID:              in.RoleID,
		CondominiumID:       in.CondominiumID,
		Department:          in.Department,
		Phone:               in.Phone,
		AvatarURL:           in.AvatarURL,
		Status:              in.Status,
		ForcePasswordChange: in.ForcePasswordChange,
	})
	if err != nil {
		return domainiam.User{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}

	hash, err := uc.Hasher.Hash(in.Password)
	if err != nil {
		return domainiam.User{}, err
	}
	return uc.Repo.Create(ctx, portsiam.UserCreateParams{
		Username:            u.Username,
		Email:               u.Email,
		PasswordHash:        hash,
		FullName:            u.FullName,
		RoleID:              u.RoleID,
		CondominiumID:       u.CondominiumID,
		Department:          u.Department,
		Phone:               u.Phone,
		AvatarURL:           u.AvatarURL,
		Status:              string(u.Status),
		ForcePasswordChange: u.ForcePasswordChange,
	})
}
