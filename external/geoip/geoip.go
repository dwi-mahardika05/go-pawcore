// Package geoip finds the country of a visitor with the IPinfo Lite API.
// The token is read from IPINFO_TOKEN; without it no lookup is made.
package geoip

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"
)

const maxCached = 10000

var (
	client = &http.Client{Timeout: 1500 * time.Millisecond}
	mu     sync.Mutex
	cache  = map[string]string{}
)

// Country returns the two letter country code of a public IP address, or "" when unknown.
func Country(ctx context.Context, ip string) string {
	addr := net.ParseIP(ip)
	token := os.Getenv("IPINFO_TOKEN")
	if token == "" || addr == nil || addr.IsPrivate() || addr.IsLoopback() {
		return ""
	}
	mu.Lock()
	code, ok := cache[addr.String()]
	mu.Unlock()
	if ok {
		return code
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.ipinfo.io/lite/"+url.PathEscape(addr.String()), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var out struct {
		CountryCode string `json:"country_code"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&out) != nil {
		return ""
	}
	mu.Lock()
	defer mu.Unlock()
	if len(cache) >= maxCached {
		clear(cache)
	}
	cache[addr.String()] = out.CountryCode
	return out.CountryCode
}
