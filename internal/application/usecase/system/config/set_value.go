package config

import (
	"context"
	"errors"
	"fmt"
	"strings"

	portssystem "github.com/macielcr7/vms-database/internal/domain/repository/system"
)

type SetValueInput struct {
	Key   string
	Value string
}

type SetValueUseCase struct {
	Repo portssystem.SystemConfigRepository
}

func (uc SetValueUseCase) Execute(ctx context.Context, in SetValueInput) error {
	if uc.Repo == nil {
		return fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}

	key := strings.TrimSpace(in.Key)
	if key == "" {
		return fmt.Errorf("%w: key is required", ErrInvalidInput)
	}

	if strings.Contains(key, " ") {
		return fmt.Errorf("%w: key is invalid", ErrInvalidInput)
	}

	value := strings.TrimSpace(in.Value)
	if strings.Contains(value, "\x00") {
		return fmt.Errorf("%w: value is invalid", ErrInvalidInput)
	}

	if err := uc.Repo.SetValueByKey(ctx, key, value); err != nil {
		if errors.Is(err, ErrInvalidInput) {
			return err
		}
		return err
	}
	return nil
}
