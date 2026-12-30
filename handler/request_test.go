package handler

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/dwi-mahardika05/go-pawcore/constants"
)

func TestPagingFrom(t *testing.T) {
	req, err := PagingFrom(httptest.NewRequest("GET", "/x?page=3&limit=25", nil))
	if err != nil || req.Page != 3 || req.Limit != 25 {
		t.Fatalf("%+v %v", req, err)
	}
	req, err = PagingFrom(httptest.NewRequest("GET", "/x", nil))
	if err != nil || req.Page != 0 || req.Limit != 0 {
		t.Fatalf("defaults stay zero: %+v %v", req, err)
	}
	if _, err = PagingFrom(httptest.NewRequest("GET", "/x?page=abc", nil)); !errors.Is(err, constants.ErrInvalid) {
		t.Fatalf("non-number must be invalid: %v", err)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "203.0.113.7:5521"
	if got := ClientIP(r); got != "203.0.113.7" {
		t.Fatal(got)
	}
	r.RemoteAddr = "203.0.113.7"
	if got := ClientIP(r); got != "203.0.113.7" {
		t.Fatal(got)
	}
}
