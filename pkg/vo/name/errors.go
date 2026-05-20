package name

import "errors"

var (
	ErrInvalidName = errors.New("name must be at least 3 characters")
)
