package handler

import (
	"fmt"
	"net"
	"net/http"
	"strconv"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/handler/dto"
)

// PagingFrom reads ?page= and ?limit=. Missing values stay 0 and a number out of range is
// clamped by core; only a value that is not a number is an error (constants.ErrInvalid).
func PagingFrom(r *http.Request) (dto.PagingRequest, error) {
	var req dto.PagingRequest
	q := r.URL.Query()
	for _, f := range []struct {
		name string
		dst  *int
	}{{"page", &req.Page}, {"limit", &req.Limit}} {
		v := q.Get(f.name)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return req, fmt.Errorf("%w: %s must be a number", constants.ErrInvalid, f.name)
		}
		*f.dst = n
	}
	return req, nil
}

// ClientIP is the address the request came from, without the port. Behind a proxy it is the
// forwarded address only when the router trusts proxy headers (TRUST_PROXY_HEADERS).
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
