package period_run

import (
	"context"
	"errors"
	"strings"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

var ErrInvalidInput = errors.New("invalid period run input")

type Service struct {
	Repo portsmedia.PeriodRunRepository
}

func (s Service) ListDue(ctx context.Context, limit uint32) (portsmedia.DuePeriodRuns, error) {
	if s.Repo == nil {
		return portsmedia.DuePeriodRuns{}, ErrInvalidInput
	}
	return s.Repo.ListDuePeriodRuns(ctx, limit)
}

func (s Service) Schedule(ctx context.Context, id uint64) (bool, error) {
	if s.Repo == nil || id == 0 {
		return false, ErrInvalidInput
	}
	return s.Repo.SchedulePeriodRun(ctx, id)
}

func (s Service) Claim(ctx context.Context, id uint64, owner string, ttl uint32) (portsmedia.PeriodRun, error) {
	owner = strings.TrimSpace(owner)
	if s.Repo == nil || id == 0 || owner == "" || len(owner) > 64 || ttl == 0 || ttl > 3600 {
		return portsmedia.PeriodRun{}, ErrInvalidInput
	}
	return s.Repo.ClaimPeriodRun(ctx, id, owner, ttl)
}

func (s Service) Finish(ctx context.Context, id uint64, owner string, replayID uint64, failed, markAttempt bool, message string) (bool, error) {
	owner = strings.TrimSpace(owner)
	if s.Repo == nil || id == 0 || replayID == 0 || owner == "" || len(owner) > 64 || (failed && markAttempt) {
		return false, ErrInvalidInput
	}
	return s.Repo.FinishPeriodRun(ctx, id, owner, replayID, failed, markAttempt, message)
}
