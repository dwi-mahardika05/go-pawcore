// Package dto holds the request and response shapes of the HTTP API. They are the only types
// that cross the handler boundary: handlers decode a request DTO, call core with plain values,
// and map the result to a response DTO. Core never sees (or imports) this package.
package dto

import "github.com/dwi-mahardika05/go-pawcore/model/paging"

// ErrorResponse is the body of every failed request.
type ErrorResponse struct {
	Code    string `json:"code"`    // stable, machine-readable, e.g. "invalid_credentials"
	Message string `json:"message"` // safe to show to the user
}

// nonNil makes a nil slice encode as [] instead of null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// ---------------------------------------------------------------- paging

// PagingRequest holds the paging query parameters of every list endpoint: ?page=1&limit=20.
// Missing values stay 0; core applies the default (page 1, 20 rows) and the bounds (limit
// 1..100), so the numbers in PagingResponse are the ones that were really used.
type PagingRequest struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

// Query hands the request to core.
func (p PagingRequest) Query() paging.Query { return paging.Query{Page: p.Page, Limit: p.Limit} }

// PagingResponse describes the page that was returned.
type PagingResponse struct {
	Page       int  `json:"page"`
	Limit      int  `json:"limit"`
	Total      int  `json:"total"`       // rows in the whole collection
	TotalPages int  `json:"total_pages"` // 0 when the collection is empty
	HasNext    bool `json:"has_next"`
	HasPrev    bool `json:"has_prev"`
}

func NewPagingResponse[T any](r paging.Result[T]) PagingResponse {
	pages := r.TotalPages()
	return PagingResponse{
		Page:       r.Page,
		Limit:      r.Limit,
		Total:      r.Total,
		TotalPages: pages,
		HasNext:    r.Page < pages,
		HasPrev:    r.Page > 1,
	}
}

// ListResponse is the body of every paged list: the items plus the paging fields, side by side:
//
//	{"items": [...], "page": 1, "limit": 20, "total": 134, "total_pages": 7, "has_next": true, "has_prev": false}
type ListResponse[T any] struct {
	Items []T `json:"items"`
	PagingResponse
}

// NewListResponse maps every item of r with fn (usually a New...Response constructor).
func NewListResponse[T, U any](r paging.Result[T], fn func(T) U) ListResponse[U] {
	mapped := paging.Map(r, fn)
	return ListResponse[U]{Items: mapped.Items, PagingResponse: NewPagingResponse(mapped)}
}
