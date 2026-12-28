package media

import (
	"errors"
	"time"
)

const (
	MaxMediaBytes        = 50 * 1024 * 1024
	DefaultS3Region      = "us-east-1"
	DefaultPresignPutTTL = 2 * time.Minute
	DefaultPresignGetTTL = 5 * time.Minute
)

var (
	ErrNotFound   = errors.New("media: not found")
	ErrTooLarge   = errors.New("media: object exceeds size limit")
	ErrInvalidKey = errors.New("media: invalid storage key")
)
