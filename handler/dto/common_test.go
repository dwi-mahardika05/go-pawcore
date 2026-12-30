package dto

import (
	"encoding/json"
	"testing"

	"github.com/dwi-mahardika05/go-pawcore/model/paging"
)

func TestListResponseShape(t *testing.T) {
	r := paging.NewResult([]int{1, 2}, paging.Query{Page: 2, Limit: 2}, 5)
	b, err := json.Marshal(NewListResponse(r, func(i int) int { return i * 10 }))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	want := map[string]any{"page": 2.0, "limit": 2.0, "total": 5.0, "total_pages": 3.0, "has_next": true, "has_prev": true}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v (%s)", k, got[k], v, b)
		}
	}
	if items, _ := got["items"].([]any); len(items) != 2 || items[0] != 10.0 {
		t.Fatalf("items: %s", b)
	}
}

func TestEmptyListEncodesAsArray(t *testing.T) {
	b, _ := json.Marshal(NewListResponse(paging.NewResult[int](nil, paging.Query{}, 0), func(i int) int { return i }))
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	if items, ok := got["items"].([]any); !ok || len(items) != 0 || got["has_next"] != false || got["total_pages"] != 0.0 {
		t.Fatalf("%s", b)
	}
}
