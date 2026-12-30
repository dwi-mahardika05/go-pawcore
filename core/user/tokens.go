package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// Tokens is the pair handed to a client after a successful sign-in or refresh.
type Tokens struct {
	AccessToken        string
	RefreshToken       string
	ExpiresIn          int64 // seconds
	MustChangePassword bool
}

type TokenConfig struct {
	JWTSecret []byte
	// PreviousSecrets are still accepted for verification (never for signing) so the secret can
	// be rotated without invalidating live tokens. See keyring.
	PreviousSecrets [][]byte
	Issuer          string
	AccessTTL       time.Duration
	RefreshTTL      time.Duration
}

// TokenManager signs and verifies JWTs and mints access/refresh token pairs. It is shared by
// the services that hand out or check tokens.
type TokenManager struct {
	cfg  TokenConfig
	keys *keyring
}

func NewTokenManager(cfg TokenConfig) *TokenManager {
	return &TokenManager{cfg: cfg, keys: newKeyring(cfg.JWTSecret, cfg.PreviousSecrets)}
}

func (m *TokenManager) sign(claims jwt.Claims) (string, error) { return m.keys.sign(claims) }

// parse verifies signature (current or previous secret), algorithm, issuer and expiry.
func (m *TokenManager) parse(token string, claims jwt.Claims, extra ...jwt.ParserOption) error {
	opts := append([]jwt.ParserOption{
		jwt.WithValidMethods([]string{"HS256"}),
		jwt.WithIssuer(m.cfg.Issuer),
		jwt.WithExpirationRequired(),
	}, extra...)
	_, err := jwt.ParseWithClaims(token, claims, m.keys.keyfunc, opts...)
	return err
}

// issue signs an access token and stores a new refresh token through sessions (the plain
// store, or the transaction the caller is in).
func (m *TokenManager) issue(ctx context.Context, sessions SessionStore, userID string, mustChange bool) (Tokens, error) {
	now := time.Now().UTC()
	access, err := m.sign(jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    m.cfg.Issuer,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(m.cfg.AccessTTL)),
		ID:        uuid.NewString(),
	})
	if err != nil {
		return Tokens{}, err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Tokens{}, err
	}
	refresh := base64.RawURLEncoding.EncodeToString(raw)
	err = sessions.SaveRefreshToken(ctx, model.RefreshToken{
		ID:        uuid.NewString(),
		UserID:    userID,
		TokenHash: hashToken(refresh),
		ExpiresAt: now.Add(m.cfg.RefreshTTL),
	})
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{
		AccessToken:        access,
		RefreshToken:       refresh,
		ExpiresIn:          int64(m.cfg.AccessTTL.Seconds()),
		MustChangePassword: mustChange,
	}, nil
}

func hashToken(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}
