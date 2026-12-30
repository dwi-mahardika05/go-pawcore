package paging

import "testing"

func TestNormalize(t *testing.T) {
	cases := []struct {
		in         Query
		page, size int
	}{
		{Query{}, 1, DefaultLimit},
		{Query{Page: -3, Limit: -1}, 1, DefaultLimit},
		{Query{Page: 2, Limit: 50}, 2, 50},
		{Query{Page: 1, Limit: 5000}, 1, MaxLimit},
		{Query{Page: MaxPage * 10, Limit: 10}, MaxPage, 10},
	}
	for _, c := range cases {
		got := c.in.Normalize()
		if got.Page != c.page || got.Limit != c.size {
			t.Errorf("%+v -> %+v, want page %d limit %d", c.in, got, c.page, c.size)
		}
	}
}

func TestOffset(t *testing.T) {
	if got := (Query{Page: 3, Limit: 20}).Offset(); got != 40 {
		t.Fatalf("offset = %d", got)
	}
	if got := (Query{}).Offset(); got != 0 {
		t.Fatalf("zero query offset = %d", got)
	}
}

func TestResult(t *testing.T) {
	r := NewResult[string](nil, Query{Page: 2, Limit: 10}, 25)
	if r.Items == nil || r.Page != 2 || r.Limit != 10 || r.TotalPages() != 3 {
		t.Fatalf("%+v pages=%d", r, r.TotalPages())
	}
	if NewResult([]int{}, Query{}, 0).TotalPages() != 0 {
		t.Fatal("empty collection has 0 pages")
	}
	m := Map(NewResult([]int{1, 2}, Query{}, 2), func(i int) string { return string(rune('a' + i)) })
	if len(m.Items) != 2 || m.Total != 2 || m.Limit != DefaultLimit {
		t.Fatalf("%+v", m)
	}
}
