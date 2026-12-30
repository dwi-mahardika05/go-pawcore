package oauthclient

import (
	"errors"
	"net/http"
	"time"

	"github.com/dwi-mahardika05/go-paw-kit/breaker"
)

// NewBreakerClient returns an HTTP client whose requests go through a circuit breaker:
// transport errors and 5xx responses count as failures, 4xx responses do not.
func NewBreakerClient(br *breaker.Breaker, timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &breakerTransport{base: http.DefaultTransport, br: br}}
}

type breakerTransport struct {
	base http.RoundTripper
	br   *breaker.Breaker
}

var errUpstream = errors.New("upstream server error")

func (t *breakerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var res *http.Response
	err := t.br.Execute(func() error {
		var rerr error
		res, rerr = t.base.RoundTrip(req)
		if rerr != nil {
			return rerr
		}
		if res.StatusCode >= 500 {
			return errUpstream
		}
		return nil
	})
	if errors.Is(err, breaker.ErrOpen) {
		return nil, err
	}
	if res != nil {
		return res, nil // a 5xx response is still a response; the caller reads its status
	}
	return nil, err
}
