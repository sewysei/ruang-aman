package handlers

import (
	"net/http"
	"strconv"
)

type paginationParams struct {
	Page  int
	Limit int
}

func parsePagination(r *http.Request) paginationParams {
	page := 1
	limit := 20
	if value, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && value > 0 {
		page = value
	}
	if value, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && value > 0 {
		limit = value
	}
	if limit > 100 {
		limit = 100
	}
	return paginationParams{Page: page, Limit: limit}
}

func paginateSlice[T any](items []T, params paginationParams) ([]T, int, int) {
	total := len(items)
	totalPages := (total + params.Limit - 1) / params.Limit
	if totalPages == 0 {
		totalPages = 1
	}
	start := (params.Page - 1) * params.Limit
	if start >= total {
		return []T{}, total, totalPages
	}
	end := start + params.Limit
	if end > total {
		end = total
	}
	return items[start:end], total, totalPages
}

func paginationFields(params paginationParams, total, totalPages int) map[string]interface{} {
	return map[string]interface{}{
		"page":        params.Page,
		"limit":       params.Limit,
		"total_items": total,
		"total_pages": totalPages,
	}
}
