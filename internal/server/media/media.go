package media

import (
	"context"
	"time"
)

type BlobStore interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

type Presigner interface {
	PresignPut(key string, ttl time.Duration) (string, map[string]string, error)
	PresignGet(key string, ttl time.Duration) (string, error)
}

type Statter interface {
	Stat(ctx context.Context, key string) (int64, error)
}

type ConstrainedPresigner interface {
	PresignPutWithMeta(key string, ttl time.Duration, contentLength int64, contentType string) (string, map[string]string, error)
}
