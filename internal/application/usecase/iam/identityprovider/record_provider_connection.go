package identityprovider

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type RecordConnectionTestInput struct {
	ProviderKey string
	TestedAt    time.Time
	Success     bool
	Message     string
}

type RecordConnectionTestUseCase struct {
	Repo portsiam.IdentityProviderRepository
}

func (uc RecordConnectionTestUseCase) Execute(ctx context.Context, in RecordConnectionTestInput) error {
	if uc.Repo == nil {
		return fmt.Errorf("%w: repo is required", ErrInvalidInput)
	}
	in.ProviderKey = strings.TrimSpace(in.ProviderKey)
	if in.ProviderKey == "" || in.TestedAt.IsZero() {
		return fmt.Errorf("%w: provider_key and tested_at are required", ErrInvalidInput)
	}
	in.Message = strings.TrimSpace(in.Message)
	if !utf8.ValidString(in.Message) || utf8.RuneCountInString(in.Message) > 500 {
		return fmt.Errorf("%w: message must be at most 500 characters", ErrInvalidInput)
	}
	return uc.Repo.RecordConnectionTest(ctx, in.ProviderKey, in.TestedAt.UTC(), in.Success, in.Message)
}
