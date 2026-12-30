package core

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/dwi-mahardika05/go-paw-kit/logger"
)

// BootstrapConfig controls what happens to administrator accounts at startup.
type BootstrapConfig struct {
	// AdminEmail and AdminPassword create a first administrator when no user has that email.
	// The account must change its password at first login. An existing user is never touched.
	AdminEmail    string
	AdminPassword string
	// DisableDefaultAdmin suspends the seeded admin@example.com account while it is still
	// untouched (never signed in, password never changed). Once someone has taken it over it is
	// left alone.
	DisableDefaultAdmin bool
}

// Bootstrapper prepares the administrator accounts at startup.
type Bootstrapper struct {
	store Store
	audit Auditor
	cfg   BootstrapConfig
}

func NewBootstrapper(store Store, audit Auditor, cfg BootstrapConfig) *Bootstrapper {
	return &Bootstrapper{store: store, audit: audit, cfg: cfg}
}

// Run is idempotent and safe to run on every start, from every instance.
func (b *Bootstrapper) Run(ctx context.Context) error {
	log := logger.FromContext(ctx).With("component", "bootstrap")
	if b.cfg.AdminEmail != "" || b.cfg.AdminPassword != "" {
		if err := b.ensureBootstrapAdmin(ctx, b.cfg.AdminEmail, b.cfg.AdminPassword); err != nil {
			log.Error("ensure bootstrap admin", "err", err)
			return err
		}
	}
	if b.cfg.DisableDefaultAdmin {
		if err := b.disablePristineDefaultAdmin(ctx); err != nil {
			log.Error("disable pristine default admin", "err", err)
			return err
		}
	}
	n, err := b.store.CountUsersWithRole(ctx, constants.RoleAdmin)
	switch {
	case err != nil:
		log.Error("count administrators", "err", err)
	case n == 0:
		log.Warn("WARNING: no active administrator exists. Set BOOTSTRAP_ADMIN_EMAIL and BOOTSTRAP_ADMIN_PASSWORD to create one.")
	default:
		log.Info("bootstrap finished", "active_admins", n)
	}
	return nil
}

func (b *Bootstrapper) ensureBootstrapAdmin(ctx context.Context, email, password string) error {
	log := logger.FromContext(ctx).With("component", "bootstrap")
	if email == "" || password == "" {
		return invalid("BOOTSTRAP_ADMIN_EMAIL and BOOTSTRAP_ADMIN_PASSWORD must be set together")
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil {
		return invalid("BOOTSTRAP_ADMIN_EMAIL is not a valid email address")
	}
	email = strings.ToLower(addr.Address)
	if err := validPassword(password, email, "Administrator"); err != nil {
		return err
	}
	if _, err := b.store.UserByEmail(ctx, email); err == nil {
		log.Info("bootstrap admin already exists, leaving it unchanged", "email", email)
		return nil
	} else if !errors.Is(err, constants.ErrNotFound) {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	var u model.User
	err = b.store.WithTx(ctx, func(tx Store) error {
		var err error
		u, err = tx.CreateUser(ctx, model.User{
			ID:                 uuid.NewString(),
			Email:              email,
			EmailVerifiedAt:    &now,
			Name:               "Administrator",
			PasswordHash:       string(hash),
			Status:             constants.StatusActive,
			MustChangePassword: true,
			CreatedAt:          now,
			UpdatedAt:          now,
		})
		if err != nil {
			return err
		}
		return tx.AssignRole(ctx, u.ID, constants.RoleAdmin, "")
	})
	if errors.Is(err, constants.ErrEmailTaken) {
		log.Info("bootstrap admin was created by another instance a moment ago", "email", email)
		return nil
	}
	if err != nil {
		return err
	}
	b.audit.Record(ctx, u.ID, "bootstrap.admin_created", "user", u.ID, nil)
	log.Info("bootstrap admin created; it must change its password at first login", "email", email, "user_id", u.ID)
	return nil
}

func (b *Bootstrapper) disablePristineDefaultAdmin(ctx context.Context) error {
	log := logger.FromContext(ctx).With("component", "bootstrap")
	u, err := b.store.UserByID(ctx, constants.DefaultAdminID)
	if errors.Is(err, constants.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	pristine := u.Status == constants.StatusActive && u.LastLoginAt == nil && u.PasswordChangedAt == nil
	if !pristine {
		log.Info("default administrator has been taken over, leaving it unchanged", "user_id", u.ID, "status", u.Status)
		return nil
	}
	if err := b.store.SetUserStatus(ctx, u.ID, constants.StatusSuspended); err != nil {
		return err
	}
	b.audit.Record(ctx, u.ID, "bootstrap.default_admin_disabled", "user", u.ID, nil)
	log.Warn("the seeded default administrator still had its well-known password and was suspended", "email", u.Email, "user_id", u.ID)
	return nil
}
