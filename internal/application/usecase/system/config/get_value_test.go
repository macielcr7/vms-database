package config

import (
	"context"
	"errors"
	"testing"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
)

type fakeSystemConfigRepo struct {
	value string
	err   error

	gotKey string
}

func (f *fakeSystemConfigRepo) GetValueByKey(_ context.Context, key string) (string, error) {
	f.gotKey = key
	return f.value, f.err
}

func (f *fakeSystemConfigRepo) SetValueByKey(context.Context, string, string) error {
	return nil
}

func TestGetValueUseCase_RepoRequired(t *testing.T) {
	uc := GetValueUseCase{}
	_, err := uc.Execute(context.Background(), GetValueInput{Key: "x"})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetValueUseCase_KeyRequired(t *testing.T) {
	uc := GetValueUseCase{Repo: &fakeSystemConfigRepo{}}
	_, err := uc.Execute(context.Background(), GetValueInput{Key: " "})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestGetValueUseCase_Ok(t *testing.T) {
	repo := &fakeSystemConfigRepo{value: "3600"}
	uc := GetValueUseCase{Repo: repo}

	v, err := uc.Execute(context.Background(), GetValueInput{Key: " replay.max_range_seconds "})
	if err != nil {
		t.Fatalf("expected nil err, got %v", err)
	}
	if v != "3600" {
		t.Fatalf("value=%q, want %q", v, "3600")
	}
	if repo.gotKey != "replay.max_range_seconds" {
		t.Fatalf("gotKey=%q, want %q", repo.gotKey, "replay.max_range_seconds")
	}
}

func TestGetValueUseCase_NotFoundBubblesUp(t *testing.T) {
	repo := &fakeSystemConfigRepo{err: portscommon.ErrNotFound}
	uc := GetValueUseCase{Repo: repo}

	_, err := uc.Execute(context.Background(), GetValueInput{Key: "replay.max_range_seconds"})
	if !errors.Is(err, portscommon.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
