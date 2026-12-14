package auth

import (
	"context"
	"testing"

	portscommon "github.com/macielcr7/vms-database/internal/domain/repository/common"
	portsiam "github.com/macielcr7/vms-database/internal/domain/repository/iam"
)

type fakeActivityLogRepo struct {
	createFn func(ctx context.Context, p portsiam.UserActivityLogCreateParams) (uint64, error)
}

func (f fakeActivityLogRepo) CreateUserActivityLog(ctx context.Context, p portsiam.UserActivityLogCreateParams) (uint64, error) {
	if f.createFn != nil {
		return f.createFn(ctx, p)
	}
	return 1, nil
}

func (f fakeActivityLogRepo) ListUserActivityLogs(ctx context.Context, filter portsiam.UserActivityLogListFilter, p portscommon.Pagination) ([]portsiam.UserActivityLog, uint64, error) {
	return nil, 0, nil
}

func (f fakeActivityLogRepo) ListUserActivityLogsPage(context.Context, portsiam.UserActivityLogListFilter, *portsiam.UserActivityLogCursor, int) ([]portsiam.UserActivityLog, error) {
	return nil, nil
}

func TestCreateUserActivityLogUseCase_Execute_requiresAction(t *testing.T) {
	uc := CreateUserActivityLogUseCase{Repo: fakeActivityLogRepo{}}
	_, err := uc.Execute(context.Background(), CreateUserActivityLogInput{ResourceType: "auth"})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestCreateUserActivityLogUseCase_Execute_validatesJSON(t *testing.T) {
	uc := CreateUserActivityLogUseCase{Repo: fakeActivityLogRepo{}}
	_, err := uc.Execute(context.Background(), CreateUserActivityLogInput{
		Action:       "auth.login.success",
		ResourceType: "auth_session",
		DetailsJSON:  "{",
	})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestCreateUserActivityLogUseCase_Execute(t *testing.T) {
	uc := CreateUserActivityLogUseCase{
		Repo: fakeActivityLogRepo{
			createFn: func(_ context.Context, p portsiam.UserActivityLogCreateParams) (uint64, error) {
				if p.Action != "auth.login.success" {
					t.Fatalf("action=%q", p.Action)
				}
				if p.SessionID != "10" {
					t.Fatalf("session_id=%q", p.SessionID)
				}
				return 9, nil
			},
		},
	}

	got, err := uc.Execute(context.Background(), CreateUserActivityLogInput{
		Action:       " auth.login.success ",
		ResourceType: "auth_session",
		SessionID:    "10",
		DetailsJSON:  `{"result":"success"}`,
	})
	if err != nil {
		t.Fatalf("Execute err=%v", err)
	}
	if got != 9 {
		t.Fatalf("log_id=%d want 9", got)
	}
}
