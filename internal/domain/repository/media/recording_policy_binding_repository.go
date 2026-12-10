package media

import (
	"context"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

type RecordingPolicyBindingRepository interface {
	List(ctx context.Context, filter domainmedia.RecordingPolicyBindingListFilter) ([]domainmedia.RecordingPolicyBinding, error)
	Upsert(ctx context.Context, params domainmedia.RecordingPolicyBindingParams) (domainmedia.RecordingPolicyBinding, error)
	Delete(ctx context.Context, scopeKind string, scopeID uint64) (bool, error)
}
