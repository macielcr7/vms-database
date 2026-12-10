package config

import (
	"context"
	"testing"
)

type setValueRepoSpy struct {
	key   string
	value string
	err   error
}

func (s *setValueRepoSpy) GetValueByKey(context.Context, string) (string, error) {
	return "", nil
}

func (s *setValueRepoSpy) SetValueByKey(_ context.Context, key, value string) error {
	s.key = key
	s.value = value
	return s.err
}

func TestSetValueUseCase_Ok(t *testing.T) {
	repo := &setValueRepoSpy{}
	uc := SetValueUseCase{Repo: repo}

	err := uc.Execute(context.Background(), SetValueInput{
		Key:   " alerts.slack.maintenance_calendar_utc ",
		Value: " 2026-12-25 ",
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if repo.key != "alerts.slack.maintenance_calendar_utc" {
		t.Fatalf("key=%q", repo.key)
	}
	if repo.value != "2026-12-25" {
		t.Fatalf("value=%q", repo.value)
	}
}

func TestSetValueUseCase_InvalidInput(t *testing.T) {
	uc := SetValueUseCase{}
	if err := uc.Execute(context.Background(), SetValueInput{}); err == nil {
		t.Fatal("expected error")
	}
}
