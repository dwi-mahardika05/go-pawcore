// Package core (site) is the business logic of the site module: settings, navigation menus and
// the public contact form. It owns the ports it needs (Store, Auditor) and never imports the
// repository or handler layers.
package core

import (
	"context"
	"time"
)

// Auditor records security-relevant events. core/user's auditor satisfies it, so the whole
// service writes to the same audit log.
type Auditor interface {
	// Record never fails the caller: a failing audit write is logged and swallowed.
	Record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any)
}

// Config tunes the module.
type Config struct {
	// ContactPerHour is how many contact messages one IP address may send per hour.
	ContactPerHour int
}

const defaultContactPerHour = 5

// Service serves the site module on behalf of a caller, enforcing permissions.
type Service struct {
	store Store
	audit Auditor
	cfg   Config
	now   func() time.Time
}

func NewService(store Store, audit Auditor, cfg Config) *Service {
	if cfg.ContactPerHour < 1 {
		cfg.ContactPerHour = defaultContactPerHour
	}
	return &Service{store: store, audit: audit, cfg: cfg, now: time.Now}
}

// record writes an audit entry. The request context may already be cancelled when the work it
// describes has been committed (the client hung up), so the entry is written without it.
func (s *Service) record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any) {
	s.audit.Record(context.WithoutCancel(ctx), actorID, action, entityType, entityID, meta)
}
