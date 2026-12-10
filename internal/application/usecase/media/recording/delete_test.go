package recording

import (
	"context"
	"errors"
	"testing"
)

type deleteRecordingRepoSpy struct {
	fakeRecordingRepo
	recordingID uint64
	deleted     bool
	err         error
}

func (s *deleteRecordingRepoSpy) Delete(_ context.Context, recordingID uint64) (bool, error) {
	s.recordingID = recordingID
	return s.deleted, s.err
}

func TestDeleteUseCase_RequiresRepo(t *testing.T) {
	_, err := (DeleteUseCase{}).Execute(context.Background(), DeleteInput{RecordingID: 1})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestDeleteUseCase_RequiresRecordingID(t *testing.T) {
	_, err := (DeleteUseCase{Repo: &deleteRecordingRepoSpy{}}).Execute(context.Background(), DeleteInput{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestDeleteUseCase_DelegatesToRepository(t *testing.T) {
	repo := &deleteRecordingRepoSpy{deleted: true}

	deleted, err := (DeleteUseCase{Repo: repo}).Execute(context.Background(), DeleteInput{RecordingID: 99})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !deleted || repo.recordingID != 99 {
		t.Fatalf("deleted=%v recordingID=%d", deleted, repo.recordingID)
	}
}
