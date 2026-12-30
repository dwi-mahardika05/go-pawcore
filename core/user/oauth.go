package core

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/dwi-mahardika05/go-paw-kit/logger"
)

const oauthStateAudience = "oauth-state"

type OAuthConfig struct {
	// PublicBaseURL is the browser-facing URL of the gateway, used to build OAuth redirect URLs.
	PublicBaseURL string
	// Clients holds client credentials per provider code. Providers without credentials stay disabled.
	Clients map[string]OAuthClient
}

// OAuthService handles sign-in with external providers. Talking to the provider is the
// gateway's job; this type decides what the result means for our accounts.
type OAuthService struct {
	store   Store
	gateway OAuthGateway
	tokens  *TokenManager
	audit   Auditor
	cfg     OAuthConfig
}

func NewOAuthService(store Store, gateway OAuthGateway, tokens *TokenManager, audit Auditor, cfg OAuthConfig) *OAuthService {
	return &OAuthService{store: store, gateway: gateway, tokens: tokens, audit: audit, cfg: cfg}
}

func (s *OAuthService) log(ctx context.Context) *slog.Logger {
	return logger.FromContext(ctx).With("component", "oauth")
}

// resolve loads a provider and its credentials. The provider's endpoints come from the
// oauth_providers table; the client id and secret come from the config. A provider is usable
// only when it is enabled in the table AND has credentials.
func (s *OAuthService) resolve(ctx context.Context, code string) (model.OAuthProvider, OAuthClient, string, error) {
	p, err := s.store.ProviderByCode(ctx, code)
	if err != nil {
		return model.OAuthProvider{}, OAuthClient{}, "", err
	}
	cl := s.cfg.Clients[code]
	if !p.Enabled || cl.ClientID == "" || cl.ClientSecret == "" {
		s.log(ctx).Warn("oauth provider is not enabled", "provider", code, "enabled_in_db", p.Enabled, "has_credentials", cl.ClientID != "" && cl.ClientSecret != "")
		return model.OAuthProvider{}, OAuthClient{}, "", invalid("oauth provider " + code + " is not enabled")
	}
	redirect := strings.TrimRight(s.cfg.PublicBaseURL, "/") + "/api/v1/auth/oauth/" + code + "/callback"
	return p, cl, redirect, nil
}

// OAuthStart returns the URL to send the browser to and a signed, short-lived state value.
// The gateway also puts the state in a cookie and compares it on callback, which binds the
// login to the browser that started it (protection against login CSRF).
func (s *OAuthService) OAuthStart(ctx context.Context, provider string) (authURL, state string, err error) {
	p, client, redirect, err := s.resolve(ctx, provider)
	if err != nil {
		return "", "", err
	}
	now := time.Now().UTC()
	state, err = s.tokens.sign(jwt.RegisteredClaims{
		Subject:   provider,
		Issuer:    s.tokens.cfg.Issuer,
		Audience:  jwt.ClaimStrings{oauthStateAudience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(10 * time.Minute)),
		ID:        uuid.NewString(),
	})
	if err != nil {
		s.log(ctx).Error("oauth start: sign state", "provider", provider, "err", err)
		return "", "", err
	}
	s.log(ctx).Info("oauth sign-in started", "provider", provider)
	return s.gateway.AuthCodeURL(p, client, redirect, state), state, nil
}

func (s *OAuthService) verifyState(state, provider string) error {
	var claims jwt.RegisteredClaims
	err := s.tokens.parse(state, &claims, jwt.WithAudience(oauthStateAudience))
	if err != nil || claims.Subject != provider {
		return constants.ErrUnauthenticated
	}
	return nil
}

// OAuthCallback finishes the login: it checks the state, exchanges the code, reads the
// provider profile, finds or creates the account and returns our own tokens.
func (s *OAuthService) OAuthCallback(ctx context.Context, provider, code, state string) (Tokens, error) {
	log := s.log(ctx).With("provider", provider)
	if code == "" {
		return Tokens{}, invalid("missing authorization code")
	}
	if err := s.verifyState(state, provider); err != nil {
		log.Warn("oauth callback refused: invalid or expired state")
		return Tokens{}, err
	}
	p, client, redirect, err := s.resolve(ctx, provider)
	if err != nil {
		return Tokens{}, err
	}

	prof, err := s.gateway.FetchProfile(ctx, p, client, redirect, code)
	if err != nil {
		// Provider details stay in the log; the caller only learns "unauthenticated" or "unavailable".
		log.Error("oauth provider call failed", "err", err)
		if errors.Is(err, constants.ErrUnavailable) {
			return Tokens{}, constants.ErrUnavailable
		}
		return Tokens{}, constants.ErrUnauthenticated
	}

	u, err := s.userForProfile(ctx, p, prof)
	if err != nil {
		if !errors.Is(err, constants.ErrInvalid) {
			log.Error("oauth: map profile to user", "err", err)
		} else {
			log.Info("oauth sign-in refused", "reason", err.Error())
		}
		return Tokens{}, err
	}
	if u.Status != constants.StatusActive {
		s.audit.Record(ctx, u.ID, "login.failed", "user", u.ID, map[string]any{"reason": "not active", "provider": provider})
		log.Warn("oauth sign-in refused: user not active", "user_id", u.ID, "status", u.Status)
		return Tokens{}, constants.ErrInvalidCredentials
	}
	if err := s.store.RecordLoginSuccess(ctx, u.ID); err != nil {
		log.Error("oauth: record login success", "user_id", u.ID, "err", err)
	}
	tokens, err := s.tokens.issue(ctx, s.store, u.ID, u.MustChangePassword)
	if err != nil {
		log.Error("oauth: issue tokens", "user_id", u.ID, "err", err)
		return Tokens{}, err
	}
	s.audit.Record(ctx, u.ID, "login.success", "user", u.ID, map[string]any{"provider": provider})
	log.Info("oauth sign-in success", "user_id", u.ID)
	return tokens, nil
}

// userForProfile maps a provider profile to a local user, linking or creating one as needed.
func (s *OAuthService) userForProfile(ctx context.Context, p model.OAuthProvider, prof OAuthProfile) (model.User, error) {
	u, err := s.resolveProfile(ctx, p, prof)
	if errors.Is(err, constants.ErrEmailTaken) || errors.Is(err, constants.ErrIdentityExists) {
		// Two first-time sign-ins for the same account raced and the other one won. Its rows
		// are committed now, so a second pass finds them instead of creating them.
		s.log(ctx).Info("oauth first sign-in raced with another request, retrying", "provider", p.Code)
		return s.resolveProfile(ctx, p, prof)
	}
	return u, err
}

func (s *OAuthService) resolveProfile(ctx context.Context, p model.OAuthProvider, prof OAuthProfile) (model.User, error) {
	log := s.log(ctx).With("provider", p.Code)
	if prof.ID == "" {
		return model.User{}, invalid("the provider did not return an account id")
	}

	// 1. Already linked.
	ident, err := s.store.IdentityByProviderUser(ctx, p.ID, prof.ID)
	if err == nil {
		return s.store.UserByID(ctx, ident.UserID)
	}
	if !errors.Is(err, constants.ErrNotFound) {
		return model.User{}, err
	}

	// 2. New to us: only trust an email address the provider has verified.
	email := strings.ToLower(strings.TrimSpace(prof.Email))
	if email == "" || !prof.EmailVerified {
		return model.User{}, invalid("the provider did not return a verified email address")
	}

	// Finding or creating the user, fixing a pre-hijacked account and linking the identity are
	// one transaction: a failure part-way leaves nothing half-linked. Audit entries are written
	// after it commits.
	var u model.User
	var afterCommit []func()
	err = s.store.WithTx(ctx, func(tx Store) error {
		afterCommit = nil
		var err error
		u, err = tx.UserByEmail(ctx, email)
		switch {
		case err == nil:
			if u.EmailVerifiedAt == nil {
				// Pre-hijack protection: someone could have registered this email with a password of
				// their own before its real owner signed in with OAuth. Verifying the email through the
				// provider makes it ours, so the old password and sessions are removed.
				if err := tx.MarkEmailVerified(ctx, u.ID); err != nil {
					return err
				}
				if err := tx.SetPassword(ctx, u.ID, "", false); err != nil {
					return err
				}
				if err := tx.RevokeUserRefreshTokens(ctx, u.ID); err != nil {
					return err
				}
				id := u.ID
				afterCommit = append(afterCommit, func() {
					log.Warn("unverified account taken over by its verified owner: password and sessions removed", "user_id", id)
				})
			}
		case errors.Is(err, constants.ErrNotFound):
			now := time.Now().UTC()
			name := strings.TrimSpace(prof.Name)
			if name == "" {
				name = email
			}
			u, err = tx.CreateUser(ctx, model.User{
				ID:              uuid.NewString(),
				Email:           email,
				EmailVerifiedAt: &now,
				Name:            name,
				Status:          constants.StatusActive,
				CreatedAt:       now,
				UpdatedAt:       now,
			})
			if err != nil {
				return err
			}
			if err := tx.AssignRole(ctx, u.ID, constants.RoleUser, ""); err != nil {
				return err
			}
			id := u.ID
			afterCommit = append(afterCommit, func() {
				s.audit.Record(ctx, id, "user.register", "user", id, map[string]any{"provider": p.Code})
				log.Info("user registered through oauth", "user_id", id)
			})
		default:
			return err
		}
		return tx.CreateIdentity(ctx, model.Identity{
			ID: uuid.NewString(), UserID: u.ID, ProviderID: p.ID, ProviderUserID: prof.ID, Email: email,
		})
	})
	if err != nil {
		return model.User{}, err
	}
	for _, a := range afterCommit {
		a()
	}
	s.audit.Record(ctx, u.ID, "identity.link", "user", u.ID, map[string]any{"provider": p.Code})
	log.Info("identity linked", "user_id", u.ID)
	return u, nil
}
