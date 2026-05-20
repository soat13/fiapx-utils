package name

import "strings"

type Name string

func New(value string) (Name, error) {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) < 3 {
		return Name(""), ErrInvalidName
	}
	return Name(trimmed), nil
}

func (n Name) String() string {
	return string(n)
}
