package server

import (
	"context"
	"errors"
	localerepo "github.com/dwi-mahardika05/go-pawcore/repository/locale"

	cfg "github.com/dwi-mahardika05/go-pawcore/config"
	httpx "github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
	pagerepo "github.com/dwi-mahardika05/go-pawcore/repository/page"
	pluginrepo "github.com/dwi-mahardika05/go-pawcore/repository/plugin"
	siterepo "github.com/dwi-mahardika05/go-pawcore/repository/site"
	repo "github.com/dwi-mahardika05/go-pawcore/repository/user"
	lifecycle "github.com/dwi-mahardika05/go-paw-kit/lifecycle"
)

// Run wires dependencies and runs every transport under the lifecycle manager:
// resources open first, servers start, and on SIGTERM/SIGINT or a server failure
// everything stops gracefully in reverse order.
//
// Wiring goes bottom-up, because each layer's constructor needs the one below it:
//
//	db, redis            connections (infra.go)
//	external             adapters to the outside world, e.g. the OAuth gateway (infra.go)
//	repository           implements each module's core.Store on the db connections (user, site, page)
//	core                 business logic on the store and the external ports (wire.go)
//	handler              HTTP routes (+ dto, middleware) on the core services (wire.go)
//
// Requests then flow the other way: handler -> core -> repository -> db.
func Run(ctx context.Context, c *cfg.Config) error {
	opts := lifecycle.Options{ShutdownTimeout: c.ShutdownTimeout, DrainDelay: c.ShutdownDrain}
	return lifecycle.Run(ctx, opts, func(m *lifecycle.Manager) error {
		// 1. Connections.
		rw, err := initDB(ctx, m, c)
		if err != nil {
			return err
		}
		cache, err := initRedis(ctx, m, c)
		if err != nil {
			return err
		}

		// 2. External adapters.
		oauthGateway := initOAuthGateway()

		// 3. Repositories, one per module.
		st := stores{user: repo.NewStore(rw), site: siterepo.NewStore(rw), page: pagerepo.NewStore(rw), plugin: pluginrepo.NewStore(rw), locale: localerepo.NewStore(rw)}

		// 4. Core. Bootstrap runs here, before any server accepts traffic.
		svc, err := registerCore(ctx, m, c, st, oauthGateway)
		if err != nil {
			return err
		}

		// 5. Handlers.
		router := httpx.NewRouter(c.TrustProxyHeaders, middleware.CORS(c.CORSAllowedOrigins))
		handlers := registerHandlers(c, svc)

		// Readiness: not shutting down, and every dependency answers.
		ready := func(ctx context.Context) error {
			if !m.Ready() {
				return errors.New("shutting down")
			}
			if err := rw.Ping(ctx); err != nil {
				return err
			}
			return cache.Ping(ctx)
		}
		httpx.RegisterHandler(router, ready, handlers...)

		httpServer := httpx.NewServer(router, ":"+c.HTTPPort)
		httpServer.UseTLS(c.TLSCertFile, c.TLSKeyFile)
		m.Server("http", httpServer.Serve, httpServer.Shutdown)
		return nil
	})
}
