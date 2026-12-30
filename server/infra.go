package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log"
	"os"
	"time"

	"github.com/dwi-mahardika05/go-paw-kit/breaker"
	lifecycle "github.com/dwi-mahardika05/go-paw-kit/lifecycle"
	cfg "github.com/dwi-mahardika05/go-pawcore/config"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	"github.com/dwi-mahardika05/go-pawcore/external/oauthclient"
	redisx "github.com/dwi-mahardika05/go-pawcore/external/redis"
)

// initDB opens the primary (and the replica, if configured) and registers their shutdown.
// With AUTO_MIGRATE it applies pending migrations first.
func initDB(ctx context.Context, m *lifecycle.Manager, c *cfg.Config) (*dbx.ReaderWriter, error) {
	if c.AutoMigrate {
		n, err := dbx.Migrate(ctx, c.DatabaseURL)
		if err != nil {
			return nil, err
		}
		log.Printf("database migrated: %d migration(s) applied", n)
	}
	rw, err := dbx.NewReaderWriter(ctx, c.DatabaseURL, c.DatabaseReadURL, dbx.Pool{
		MaxOpen:          c.DBMaxOpen,
		MaxIdle:          c.DBMaxIdle,
		ConnMaxLifetime:  c.DBConnMaxLifetime,
		StatementTimeout: c.DBStatementTimeout,
	})
	if err != nil {
		return nil, err
	}
	m.OnClose("database", rw.Close)
	return rw, nil
}

func initRedis(ctx context.Context, m *lifecycle.Manager, c *cfg.Config) (*redisx.Client, error) {
	tlsConfig, err := redisTLS(c)
	if err != nil {
		return nil, err
	}
	cache := redisx.New(c.RedisAddr, c.RedisPassword, c.RedisDB, tlsConfig)
	m.OnClose("redis", func(context.Context) error { return cache.Close() })
	if err := cache.Ping(ctx); err != nil {
		return nil, err
	}
	return cache, nil
}

// redisTLS returns nil when REDIS_TLS is off.
func redisTLS(c *cfg.Config) (*tls.Config, error) {
	if !c.RedisTLS {
		return nil, nil
	}
	conf := &tls.Config{MinVersion: tls.VersionTLS12}
	if c.RedisCAFile == "" {
		return conf, nil
	}
	pem, err := os.ReadFile(c.RedisCAFile)
	if err != nil {
		return nil, err
	}
	conf.RootCAs = x509.NewCertPool()
	if !conf.RootCAs.AppendCertsFromPEM(pem) {
		return nil, errors.New("REDIS_CA_FILE has no valid certificate")
	}
	return conf, nil
}

// initOAuthGateway builds the HTTP adapter for OAuth providers behind a circuit breaker, so an
// unhealthy provider is cut off instead of piling up requests. It satisfies core's OAuthGateway.
func initOAuthGateway() *oauthclient.Gateway {
	br := breaker.New(breaker.Config{
		Name:             "oauth",
		FailureThreshold: 5,
		OpenTimeout:      30 * time.Second,
		IsFailure:        func(error) bool { return true },
		OnStateChange: func(name string, from, to breaker.State) {
			log.Printf("circuit breaker %s: %s -> %s", name, from, to)
		},
	})
	return oauthclient.New(oauthclient.NewBreakerClient(br, 10*time.Second))
}
