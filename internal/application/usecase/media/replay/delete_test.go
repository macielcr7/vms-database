package replay

import (
	"context"
	"errors"
	"testing"
)

type deleteReplayRepoSpy struct {
	fakeReplayRepo
	replaySessionID uint64
	deleted         bool
	err             error
}

func (s *deleteReplayRepoSpy) Delete(_ context.Context, replaySessionID uint64) (bool, error) {
	s.replaySessionID = replaySessionID
	return s.deleted, s.err
}

func TestDeleteUseCase_RequiresRepo(t *testing.T) {
	_, err := (DeleteUseCase{}).Execute(context.Background(), DeleteInput{ReplaySessionID: 1})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestDeleteUseCase_RequiresReplaySessionID(t *testing.T) {
	_, err := (DeleteUseCase{Repo: &deleteReplayRepoSpy{}}).Execute(context.Background(), DeleteInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestDeleteUseCase_DelegatesToRepository(t *testing.T) {
	repo := &deleteReplayRepoSpy{deleted: true}

	deleted, err := (DeleteUseCase{Repo: repo}).Execute(context.Background(), DeleteInput{ReplaySessionID: 77})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !deleted || repo.replaySessionID != 77 {
		t.Fatalf("deleted=%v replaySessionID=%d", deleted, repo.replaySessionID)
	}
}
