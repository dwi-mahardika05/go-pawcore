// Package paging is the page-based paging shared by every list in the service.
//
// A caller asks with a Query (page number and page size), core normalizes it, the repository
// answers with one page of rows plus the total count, and core returns a Result. The handler
// turns a Result into the JSON shape in handler/dto (ListResponse).
package paging

const (
	// DefaultLimit is the page size when the caller gives none.
	DefaultLimit = 20
	// MaxLimit is the largest page size a caller may ask for.
	MaxLimit = 100
	// MaxPage keeps (page-1)*limit far away from overflowing an int.
	MaxPage = 1_000_000
)

// Query is what the caller asked for. Zero values mean "use the default".
type Query struct {
	Page  int // 1-based
	Limit int // rows per page
}

// Normalize applies the defaults and bounds: page 1..MaxPage, limit 1..MaxLimit (DefaultLimit
// when unset).
func (q Query) Normalize() Query {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Page > MaxPage {
		q.Page = MaxPage
	}
	switch {
	case q.Limit <= 0:
		q.Limit = DefaultLimit
	case q.Limit > MaxLimit:
		q.Limit = MaxLimit
	}
	return q
}

// Offset is the number of rows to skip for this page.
func (q Query) Offset() int {
	n := q.Normalize()
	return (n.Page - 1) * n.Limit
}

// Result is one page of items together with the numbers that describe it. Page and Limit are
// the normalized values that were actually used, so the response never lies about them.
type Result[T any] struct {
	Items []T
	Page  int
	Limit int
	Total int // rows in the whole collection, not only on this page
}

// NewResult builds a Result. A nil items slice becomes an empty one, so it encodes as [].
func NewResult[T any](items []T, q Query, total int) Result[T] {
	q = q.Normalize()
	if items == nil {
		items = []T{}
	}
	return Result[T]{Items: items, Page: q.Page, Limit: q.Limit, Total: total}
}

// TotalPages is the number of pages the whole collection needs (0 when it is empty).
func (r Result[T]) TotalPages() int {
	if r.Total <= 0 || r.Limit <= 0 {
		return 0
	}
	return (r.Total + r.Limit - 1) / r.Limit
}

// Map converts the items of a Result and keeps its paging numbers.
func Map[T, U any](r Result[T], fn func(T) U) Result[U] {
	items := make([]U, len(r.Items))
	for i, it := range r.Items {
		items[i] = fn(it)
	}
	return Result[U]{Items: items, Page: r.Page, Limit: r.Limit, Total: r.Total}
}
