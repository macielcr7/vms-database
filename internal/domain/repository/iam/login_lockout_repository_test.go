package iam

import (
	"context"
	"testing"

	domainiam "github.com/macielcr7/vms-database/internal/domain/entity/iam"
)

type loginLockoutRepoStub struct{}

func (loginLockoutRepoStub) Get(context.Context, string, string) (domainiam.AuthLoginLockout, error) {
	return domainiam.AuthLoginLockout{}, nil
}

func (loginLockoutRepoStub) RegisterFailure(context.Context, RegisterLoginFailureParams) (RegisterLoginFailureOutput, error) {
	return RegisterLoginFailureOutput{}, nil
}

func (loginLockoutRepoStub) Clear(context.Context, string, string) (bool, error) {
	return true, nil
}

func TestLoginLockoutRepositoryContract(t *testing.T) {
	t.Parallel()

	var repo LoginLockoutRepository = loginLockoutRepoStub{}
	if repo == nil {
		t.Fatalf("expected repository")
	}
}

var _ LoginLockoutRepository = loginLockoutRepoStub{}
