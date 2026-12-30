package redis

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"time"

	goredis "github.com/redis/go-redis/v9"

	cachex "github.com/dwi-mahardika05/go-pawcore/cache"
	breaker "github.com/dwi-mahardika05/go-paw-kit/breaker"
)

// Client talks to Redis through a circuit breaker: when Redis keeps failing, calls fail fast
// with breaker.ErrOpen instead of piling up, so a cache outage does not take the service down.
// Callers should treat any error from the cache as a miss and fall back to the source of truth.
type Client struct {
	rdb *goredis.Client
	br  *breaker.Breaker
}

var _ cachex.Cache = (*Client)(nil)

// New builds a client. A non-nil tlsConfig connects over TLS.
func New(addr, password string, db int, tlsConfig *tls.Config) *Client {
	return &Client{
		rdb: goredis.NewClient(&goredis.Options{
			Addr: addr, Password: password, DB: db, TLSConfig: tlsConfig,
			DialTimeout: 2 * time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second,
		}),
		br: breaker.New(breaker.Config{
			Name:             "redis",
			FailureThreshold: 5,
			OpenTimeout:      30 * time.Second,
			// A missing key is a normal answer, not a failure.
			IsFailure: func(err error) bool { return !errors.Is(err, goredis.Nil) },
			OnStateChange: func(name string, from, to breaker.State) {
				log.Printf("circuit breaker %s: %s -> %s", name, from, to)
			},
		}),
	}
}

// Ping bypasses the breaker so readiness reflects the real state of Redis.
func (c *Client) Ping(ctx context.Context) error { return c.rdb.Ping(ctx).Err() }

func (c *Client) Close() error { return c.rdb.Close() }

func (c *Client) Get(ctx context.Context, key string) (string, error) {
	var v string
	err := c.br.Execute(func() error {
		var e error
		v, e = c.rdb.Get(ctx, key).Result()
		return e
	})
	return v, err
}

func (c *Client) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return c.br.Execute(func() error { return c.rdb.Set(ctx, key, value, ttl).Err() })
}

func (c *Client) Delete(ctx context.Context, key string) error {
	return c.br.Execute(func() error { return c.rdb.Del(ctx, key).Err() })
}
