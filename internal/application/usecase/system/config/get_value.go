package config

import (
	"context"
	"errors"
	"fmt"
	"strings"

	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

var ErrInvalidInput = errors.New("invalid input")

type GetValueInput struct {
	Key string
}

type GetValueUseCase struct {
	Repo portssystem.SystemConfigRepository
}

func (uc GetValueUseCase) Execute(ctx context.Context, in GetValueInput) (string, error) {
	if uc.Repo == nil {
		return "", fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	key := strings.TrimSpace(in.Key)
	if key == "" {
		return "", fmt.Errorf("%w: key is required", ErrInvalidInput)
	}

	return uc.Repo.GetValueByKey(ctx, key)
}
