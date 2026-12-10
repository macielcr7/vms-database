package system

import "context"

type SystemConfigRepository interface {
	GetValueByKey(ctx context.Context, key string) (string, error)
	SetValueByKey(ctx context.Context, key, value string) error
}
