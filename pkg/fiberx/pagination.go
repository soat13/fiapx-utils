package fiberx

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/soat13/fiapx-utils/pkg/vo/paging"
)

func NewPagination(ctx *fiber.Ctx, defaultLimit, defaultOffset int) *paging.Paging {
	limit := stringToIntOrDefault(ctx.Query("limit"), defaultLimit)
	offset := stringToIntOrDefault(ctx.Query("offset"), defaultOffset)
	return paging.New(limit, offset)
}

func stringToIntOrDefault(s string, def int) int {
	if s == "" {
		return def
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return def
}
