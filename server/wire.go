package server

import (
	"context"
	"strings"

	cfg "github.com/dwi-mahardika05/go-pawcore/config"
	localecore "github.com/dwi-mahardika05/go-pawcore/core/locale"
	mediacore "github.com/dwi-mahardika05/go-pawcore/core/media"
	pagecore "github.com/dwi-mahardika05/go-pawcore/core/page"
	plugincore "github.com/dwi-mahardika05/go-pawcore/core/plugin"
	sitecore "github.com/dwi-mahardika05/go-pawcore/core/site"
	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	"github.com/dwi-mahardika05/go-pawcore/external/fileservice"
	httpx "github.com/dwi-mahardika05/go-pawcore/handler"
	localeHttpx "github.com/dwi-mahardika05/go-pawcore/handler/locale"
	mediaHttpx "github.com/dwi-mahardika05/go-pawcore/handler/media"
	pageHttpx "github.com/dwi-mahardika05/go-pawcore/handler/page"
	pluginHttpx "github.com/dwi-mahardika05/go-pawcore/handler/plugin"
	siteHttpx "github.com/dwi-mahardika05/go-pawcore/handler/site"
	userHttpx "github.com/dwi-mahardika05/go-pawcore/handler/user"
	lifecycle "github.com/dwi-mahardika05/go-paw-kit/lifecycle"
)

// stores are the persistence ports of every module, built on the same database pools.
type stores struct {
	user   core.Store
	site   sitecore.Store
	page   pagecore.Store
	plugin plugincore.Store
	locale localecore.Store
}

// services are the core services the handlers need.
type services struct {
	auth    *core.AuthService
	oauth   *core.OAuthService
	users   *core.UserService
	roles   *core.RoleService
	site    *sitecore.Service
	pages   *pagecore.Service
	plugins *plugincore.Service
	locales *localecore.Service
	media   *mediacore.Service
}

// registerCore builds the core services on the store and the external ports, runs the
// administrator bootstrap and, when enabled, registers the janitor as a background server.
func registerCore(ctx context.Context, m *lifecycle.Manager, c *cfg.Config, st stores, oauth core.OAuthGateway) (*services, error) {
	store := st.user
	audit := core.NewAuditor(store)

	previous := make([][]byte, len(c.JWTPreviousSecrets))
	for i, s := range c.JWTPreviousSecrets {
		previous[i] = []byte(s)
	}
	tokens := core.NewTokenManager(core.TokenConfig{
		JWTSecret:       []byte(c.JWTSecret),
		PreviousSecrets: previous,
		Issuer:          c.JWTIssuer,
		AccessTTL:       c.AccessTokenTTL,
		RefreshTTL:      c.RefreshTokenTTL,
	})

	svc := &services{
		auth: core.NewAuthService(store, tokens, audit, core.AuthConfig{
			MaxLoginAttempts:     c.MaxLoginAttempts,
			LockFor:              c.LoginLockFor,
			RegistrationDisabled: c.RegistrationDisabled,
			AuthFromPrimary:      c.AuthFromPrimary,
		}),
		oauth: core.NewOAuthService(store, oauth, tokens, audit, core.OAuthConfig{
			PublicBaseURL: c.PublicBaseURL,
			Clients: map[string]core.OAuthClient{
				"google": {ClientID: c.GoogleClientID, ClientSecret: c.GoogleClientSecret},
				"github": {ClientID: c.GithubClientID, ClientSecret: c.GithubClientSecret},
			},
		}),
		users: core.NewUserService(store, audit),
		roles: core.NewRoleService(store, audit),
		// The same auditor serves every module, so they all write to one audit log.
		site:    sitecore.NewService(st.site, audit, sitecore.Config{ContactPerHour: c.ContactPerHour}),
		locales: localecore.NewService(st.locale),
		pages:   pagecore.NewService(st.page, audit),
		plugins: plugincore.NewService(st.plugin, audit, plugincore.NewRuntime(plugincore.RuntimeConfig{
			PluginDir:    c.PluginDir,
			RunDir:       c.PluginRunDir,
			DatabaseURL:  c.DatabaseURL,
			StartTimeout: c.PluginStartTimeout,
		})),
	}

	svc.media = mediacore.NewService(fileservice.New(c.FileServiceURL, c.FileServiceProject, c.FileServiceSecret), audit, mediacore.Config{
		PublicBucket: c.FilePublicBucket,
	})

	if err := core.NewBootstrapper(store, audit, core.BootstrapConfig{
		AdminEmail:          c.BootstrapAdminEmail,
		AdminPassword:       c.BootstrapAdminPassword,
		DisableDefaultAdmin: c.DisableDefaultAdmin,
	}).Run(ctx); err != nil {
		return nil, err
	}

	if c.JanitorInterval > 0 {
		janitor := core.NewJanitor(store, core.JanitorConfig{
			Interval:       c.JanitorInterval,
			TokenRetention: c.TokenRetention,
			AuditRetention: c.AuditRetention,
		})
		m.Server("janitor", janitor.Serve, janitor.Shutdown)
	}
	// Plugins start with the server. They are stopped by OnClose, i.e. after the HTTP server has
	// drained (closers run after servers) and before the database closes (reverse order).
	m.Server("plugins", svc.plugins.Serve, svc.plugins.Stop)
	m.OnClose("plugins", svc.plugins.Close)
	return svc, nil
}

// registerHandlers builds every HTTP handler. To add a module, add its handler to this list.
func registerHandlers(c *cfg.Config, svc *services) []httpx.Handler {
	guards := httpx.NewGuards(svc.auth)
	secure := strings.HasPrefix(c.PublicBaseURL, "https://")
	return []httpx.Handler{
		userHttpx.NewAuthHandler(svc.auth, svc.oauth, guards, secure),
		userHttpx.NewUserHandler(svc.users, guards),
		userHttpx.NewRoleHandler(svc.roles, guards),
		siteHttpx.NewSettingHandler(svc.site, guards),
		siteHttpx.NewMenuHandler(svc.site, guards),
		siteHttpx.NewMessageHandler(svc.site, guards),
		pageHttpx.NewPageHandler(svc.pages, guards),
		localeHttpx.NewHandler(svc.locales, guards),
		pluginHttpx.NewPluginHandler(svc.plugins, guards),
		mediaHttpx.NewHandler(svc.media, guards),
	}
}
