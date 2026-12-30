package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/dwi-mahardika05/go-paw-kit/logger"
)

type AuthConfig struct {
	// Accounts lock for LockFor after MaxLoginAttempts consecutive wrong passwords (defaults 5 and 15m).
	MaxLoginAttempts int
	LockFor          time.Duration

	// RegistrationDisabled turns the public Register RPC off (accounts are then created by
	// an administrator, OAuth, or the bootstrap step).
	RegistrationDisabled bool
	// AuthFromPrimary makes Authenticate read from the primary database instead of the replica,
	// so a suspension or role change is visible at once and never waits for replica lag.
	AuthFromPrimary bool
}

// AuthService holds registration, password sign-in, token refresh and request authentication.
type AuthService struct {
	store     Store
	tokens    *TokenManager
	audit     Auditor
	cfg       AuthConfig
	dummyHash []byte
}

func NewAuthService(store Store, tokens *TokenManager, audit Auditor, cfg AuthConfig) *AuthService {
	if cfg.MaxLoginAttempts <= 0 {
		cfg.MaxLoginAttempts = 5
	}
	if cfg.LockFor <= 0 {
		cfg.LockFor = 15 * time.Minute
	}
	h, _ := bcrypt.GenerateFromPassword([]byte("timing-equalizer"), bcrypt.DefaultCost)
	return &AuthService{store: store, tokens: tokens, audit: audit, cfg: cfg, dummyHash: h}
}

func (s *AuthService) log(ctx context.Context) *slog.Logger {
	return logger.FromContext(ctx).With("component", "auth")
}

// Register creates a password account and gives it the default "user" role. The account and
// its role are created in one transaction, so a failure never leaves a user without a role.
func (s *AuthService) Register(ctx context.Context, name, email, password string) (model.User, error) {
	log := s.log(ctx)
	if s.cfg.RegistrationDisabled {
		log.Warn("registration refused: registration is disabled")
		return model.User{}, fmt.Errorf("%w: registration is disabled", constants.ErrForbidden)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return model.User{}, invalid("name is required")
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil {
		return model.User{}, invalid("email is not valid")
	}
	if err := validPassword(password, addr.Address, name); err != nil {
		return model.User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		log.Error("register: hash password", "err", err)
		return model.User{}, err
	}
	now := time.Now().UTC()
	var u model.User
	err = s.store.WithTx(ctx, func(tx Store) error {
		var err error
		u, err = tx.CreateUser(ctx, model.User{
			ID:           uuid.NewString(),
			Email:        strings.ToLower(addr.Address),
			Name:         name,
			PasswordHash: string(hash),
			Status:       constants.StatusActive,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
		if err != nil {
			return err
		}
		return tx.AssignRole(ctx, u.ID, constants.RoleUser, "")
	})
	if errors.Is(err, constants.ErrEmailTaken) {
		log.Info("registration refused: email already registered")
		return model.User{}, err
	}
	if err != nil {
		log.Error("register failed", "err", err)
		return model.User{}, err
	}
	u.Roles = []string{constants.RoleUser}
	s.audit.Record(ctx, u.ID, "user.register", "user", u.ID, nil)
	log.Info("user registered", "user_id", u.ID)
	return u, nil
}

// Login checks the credentials and returns a fresh access/refresh token pair.
// Every failure returns the same error, so the response does not reveal whether the email
// exists, is locked or is suspended; the audit log and the server log record the real reason.
func (s *AuthService) Login(ctx context.Context, email, password string) (Tokens, error) {
	log := s.log(ctx)
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.store.UserByEmail(ctx, email)
	if errors.Is(err, constants.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password)) // keep timing similar
		s.audit.Record(ctx, "", "login.failed", "user", "", map[string]any{"reason": "unknown email"})
		log.Warn("login failed", "reason", "unknown email")
		return Tokens{}, constants.ErrInvalidCredentials
	}
	if err != nil {
		log.Error("login: load user", "err", err)
		return Tokens{}, err
	}

	now := time.Now()
	switch {
	case u.LockedUntil != nil && now.Before(*u.LockedUntil):
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		s.audit.Record(ctx, u.ID, "login.failed", "user", u.ID, map[string]any{"reason": "locked"})
		log.Warn("login failed", "reason", "locked", "user_id", u.ID, "locked_until", *u.LockedUntil)
		return Tokens{}, constants.ErrInvalidCredentials
	case u.Status != constants.StatusActive || u.PasswordHash == "":
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		s.audit.Record(ctx, u.ID, "login.failed", "user", u.ID, map[string]any{"reason": "not allowed to use a password"})
		log.Warn("login failed", "reason", "not allowed to use a password", "user_id", u.ID, "status", u.Status)
		return Tokens{}, constants.ErrInvalidCredentials
	}

	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		if err := s.store.RecordLoginFailure(ctx, u.ID, s.cfg.MaxLoginAttempts, s.cfg.LockFor); err != nil {
			log.Error("record login failure", "user_id", u.ID, "err", err)
		}
		s.audit.Record(ctx, u.ID, "login.failed", "user", u.ID, map[string]any{"reason": "wrong password"})
		log.Warn("login failed", "reason", "wrong password", "user_id", u.ID)
		return Tokens{}, constants.ErrInvalidCredentials
	}

	if err := s.store.RecordLoginSuccess(ctx, u.ID); err != nil {
		log.Error("record login success", "user_id", u.ID, "err", err)
	}
	tokens, err := s.tokens.issue(ctx, s.store, u.ID, u.MustChangePassword)
	if err != nil {
		log.Error("login: issue tokens", "user_id", u.ID, "err", err)
		return Tokens{}, err
	}
	s.audit.Record(ctx, u.ID, "login.success", "user", u.ID, nil)
	log.Info("login success", "user_id", u.ID)
	return tokens, nil
}

// Refresh rotates the refresh token: the old one is revoked and a new pair is returned.
// Revoking and issuing happen in one transaction, and the revoke is a single conditional
// UPDATE, so of two concurrent requests with the same token exactly one succeeds.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	log := s.log(ctx)
	hash := hashToken(refreshToken)
	t, err := s.store.RefreshTokenByHash(ctx, hash)
	if errors.Is(err, constants.ErrNotFound) {
		log.Debug("refresh refused", "reason", "unknown token")
		return Tokens{}, constants.ErrUnauthenticated
	}
	if err != nil {
		log.Error("refresh: load token", "err", err)
		return Tokens{}, err
	}
	if t.RevokedAt != nil {
		// An already-rotated token was presented again. Assume it leaked and end every session of that user.
		if err := s.store.RevokeUserRefreshTokens(ctx, t.UserID); err != nil {
			log.Error("refresh: revoke sessions after token reuse", "user_id", t.UserID, "err", err)
		}
		s.audit.Record(ctx, t.UserID, "token.reuse_detected", "user", t.UserID, nil)
		log.Warn("refresh token reuse detected, all sessions revoked", "user_id", t.UserID)
		return Tokens{}, constants.ErrUnauthenticated
	}
	if time.Now().After(t.ExpiresAt) {
		log.Debug("refresh refused", "reason", "expired", "user_id", t.UserID)
		return Tokens{}, constants.ErrUnauthenticated
	}
	u, err := s.store.UserByID(ctx, t.UserID)
	if err != nil || u.Status != constants.StatusActive {
		log.Info("refresh refused", "reason", "user missing or not active", "user_id", t.UserID)
		return Tokens{}, constants.ErrUnauthenticated
	}

	var tokens Tokens
	err = s.store.WithTx(ctx, func(tx Store) error {
		if err := tx.ConsumeRefreshToken(ctx, hash); err != nil {
			return err
		}
		var ierr error
		tokens, ierr = s.tokens.issue(ctx, tx, u.ID, u.MustChangePassword)
		return ierr
	})
	if errors.Is(err, constants.ErrNotFound) {
		// Lost a race: another request used this token between our read and our update. The
		// winner holds the new pair; this caller simply is not authenticated.
		s.audit.Record(ctx, u.ID, "token.refresh_race", "user", u.ID, nil)
		log.Info("refresh lost a race with a concurrent request", "user_id", u.ID)
		return Tokens{}, constants.ErrUnauthenticated
	}
	if err != nil {
		log.Error("refresh failed", "user_id", u.ID, "err", err)
		return Tokens{}, err
	}
	log.Debug("token refreshed", "user_id", u.ID)
	return tokens, nil
}

// Logout revokes the given refresh token. Unknown tokens are ignored.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	if err := s.store.RevokeRefreshToken(ctx, hashToken(refreshToken)); err != nil {
		s.log(ctx).Error("logout: revoke refresh token", "err", err)
		return err
	}
	return nil
}

// Authenticate verifies an access token and loads the caller's current status, roles and
// permissions (one query), so suspensions and role changes take effect immediately instead of
// at expiry. A token issued before the user's last password change is rejected, so changing
// a password also ends the sessions that already hold an access token.
func (s *AuthService) Authenticate(ctx context.Context, accessToken string) (model.Principal, error) {
	log := s.log(ctx)
	var claims jwt.RegisteredClaims
	err := s.tokens.parse(accessToken, &claims)
	// Tokens with an audience are not access tokens (OAuth state tokens carry one).
	if err != nil || claims.Subject == "" || len(claims.Audience) > 0 {
		log.Debug("access token rejected", "err", err)
		return model.Principal{}, constants.ErrUnauthenticated
	}
	snap, err := s.store.LoadAccess(ctx, claims.Subject, s.cfg.AuthFromPrimary)
	if errors.Is(err, constants.ErrNotFound) {
		log.Debug("access token rejected", "reason", "user not found", "user_id", claims.Subject)
		return model.Principal{}, constants.ErrUnauthenticated
	}
	if err != nil {
		log.Error("authenticate: load access", "user_id", claims.Subject, "err", err)
		return model.Principal{}, err
	}
	if snap.Status != constants.StatusActive {
		log.Info("access token rejected", "reason", "user not active", "user_id", claims.Subject, "status", snap.Status)
		return model.Principal{}, constants.ErrUnauthenticated
	}
	// Compared in whole seconds: both sides come from this service's clock, truncated by JWT.
	if changed := snap.PasswordChangedAt; changed != nil && claims.IssuedAt != nil && claims.IssuedAt.Unix() < changed.Unix() {
		log.Info("access token rejected", "reason", "issued before password change", "user_id", claims.Subject)
		return model.Principal{}, constants.ErrUnauthenticated
	}
	return snap.Principal, nil
}

// ChangePassword sets a new password, ends every session and returns fresh tokens. The
// password change, the session revocation and the new token pair are one transaction.
// Accounts without a password (OAuth only) may set one without giving a current password.
func (s *AuthService) ChangePassword(ctx context.Context, p model.Principal, current, next string) (Tokens, error) {
	log := s.log(ctx)
	u, err := s.store.UserByID(ctx, p.UserID)
	if err != nil {
		return Tokens{}, err
	}
	if u.PasswordHash != "" && bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		log.Warn("password change refused: wrong current password", "user_id", u.ID)
		return Tokens{}, invalid("current password is incorrect")
	}
	if err := validPassword(next, u.Email, u.Name); err != nil {
		return Tokens{}, err
	}
	if next == current {
		return Tokens{}, invalid("the new password must differ from the current one")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(next), bcrypt.DefaultCost)
	if err != nil {
		log.Error("change password: hash", "user_id", u.ID, "err", err)
		return Tokens{}, err
	}
	var tokens Tokens
	err = s.store.WithTx(ctx, func(tx Store) error {
		if err := tx.SetPassword(ctx, u.ID, string(hash), false); err != nil {
			return err
		}
		if err := tx.RevokeUserRefreshTokens(ctx, u.ID); err != nil {
			return err
		}
		var ierr error
		tokens, ierr = s.tokens.issue(ctx, tx, u.ID, false)
		return ierr
	})
	if err != nil {
		log.Error("change password failed", "user_id", u.ID, "err", err)
		return Tokens{}, err
	}
	s.audit.Record(ctx, u.ID, "password.changed", "user", u.ID, nil)
	log.Info("password changed, sessions revoked", "user_id", u.ID)
	return tokens, nil
}
