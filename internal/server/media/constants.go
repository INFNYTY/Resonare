package media

import "errors"

const (
	MaxMediaBytes   = 10 * 1024 * 1024
	DefaultS3Region = "us-east-1"
)

var (
	ErrNotFound   = errors.New("media: not found")
	ErrTooLarge   = errors.New("media: object exceeds size limit")
	ErrInvalidKey = errors.New("media: invalid storage key")
)
