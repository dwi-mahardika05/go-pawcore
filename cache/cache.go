package cache

import (
	"context"
	"time"
)

// Cache abstracts cache operations so core logic does not depend on Redis.
type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}
