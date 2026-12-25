package dvr

import (
	"errors"
	"testing"

	portscatalog "github.com/macielcr7/vms-database/internal/domain/repository/catalog"
)

func TestUpdateDvrCondominium(t *testing.T) {
	current, target, zero := uint64(11), uint64(27), uint64(0)
	for _, tc := range []struct {
		name    string
		dest    *uint64
		clear   bool
		invalid bool
	}{
		{"preserve", nil, false, false},
		{"assign", &target, false, false},
		{"clear", nil, true, false},
		{"zero", &zero, false, true},
		{"conflicting", &target, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeUpdateRepo{}
			patch := portscatalog.DvrUpdatePatch{CondominiumID: tc.dest, ClearCondominium: tc.clear, ExpectedCondominiumID: &current, TransferUserID: 21, TransferRoleID: 24}
			_, err := (UpdateUseCase{Repo: repo}).Execute(t.Context(), UpdateInput{DvrID: 4, Patch: patch})
			if tc.invalid {
				if !errors.Is(err, ErrInvalidInput) || repo.id != 0 {
					t.Fatalf("err=%v write=%d", err, repo.id)
				}
				return
			}
			if err != nil || repo.id != 4 || repo.patch != patch {
				t.Fatalf("err=%v patch=%+v", err, repo.patch)
			}
		})
	}
}
