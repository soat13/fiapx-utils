package paging

import "strconv"

type Paging struct {
	Limit  int
	Offset int
}

func New(limit, offset int) *Paging {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return &Paging{Limit: limit, Offset: offset}
}

func AtoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}
