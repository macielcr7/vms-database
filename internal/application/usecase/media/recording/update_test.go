package recording

import (
	"context"
	"testing"

	portsmedia "github.com/macielcr7/vms-database/internal/domain/repository/media"
)

func TestUpdateUseCase_Execute_requiresId(t *testing.T) {
	uc := UpdateUseCase{Repo: fakeRecordingRepo{}}
	_, err := uc.Execute(context.Background(), UpdateInput{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestUpdateUseCase_Execute_propagatesRootRecordingID(t *testing.T) {
	rootRecordingID := uint64(99)
	repo := &updateRecordingRepoSpy{}
	uc := UpdateUseCase{Repo: repo}

	updated, err := uc.Execute(context.Background(), UpdateInput{
		RecordingID: 42,
		Patch: portsmedia.RecordingUpdatePatch{
			RootRecordingID: &rootRecordingID,
		},
	})
	if err != nil {
		t.Fatalf("Execute() err=%v", err)
	}
	if !updated {
		t.Fatal("updated=false want true")
	}
	if repo.recordingID != 42 {
		t.Fatalf("recordingID=%d want 42", repo.recordingID)
	}
	if repo.patch.RootRecordingID == nil || *repo.patch.RootRecordingID != rootRecordingID {
		t.Fatalf("root_recording_id=%v want %d", repo.patch.RootRecordingID, rootRecordingID)
	}
}

type updateRecordingRepoSpy struct {
	fakeRecordingRepo
	recordingID uint64
	patch       portsmedia.RecordingUpdatePatch
}

func (s *updateRecordingRepoSpy) Update(_ context.Context, recordingID uint64, patch portsmedia.RecordingUpdatePatch) (bool, error) {
	s.recordingID = recordingID
	s.patch = patch
	return true, nil
}
