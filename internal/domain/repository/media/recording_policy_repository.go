package media

import (
	"context"

	domainmedia "github.com/macielcr7/vms-database/internal/domain/entity/media"
)

type RecordingPolicyRepository interface {
	List(ctx context.Context) ([]domainmedia.RecordingPolicy, error)
	Replace(ctx context.Context, items []domainmedia.RecordingPolicyParams) ([]domainmedia.RecordingPolicy, error)
}
