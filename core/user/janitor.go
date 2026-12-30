package core

import (
	"context"
	"sync"
	"time"

	"github.com/dwi-mahardika05/go-paw-kit/logger"
)

// JanitorStore is the part of the store the janitor needs.
type JanitorStore interface {
	PurgeRefreshTokens(ctx context.Context, before time.Time) (int64, error)
	PurgeAudit(ctx context.Context, before time.Time) (int64, error)
}

// JanitorConfig controls the background clean-up of data that only grows.
type JanitorConfig struct {
	// Interval between runs. Zero or negative disables the janitor.
	Interval time.Duration
	// TokenRetention is how long an expired or revoked refresh token is kept (for reuse
	// detection and forensics) before it is deleted.
	TokenRetention time.Duration
	// AuditRetention is how long audit entries are kept. Zero keeps them forever; set it only
	// when your compliance rules allow deleting history.
	AuditRetention time.Duration
}

// Janitor deletes old refresh tokens and, optionally, old audit entries. It is safe to run on
// several instances at once: the deletes are idempotent.
type Janitor struct {
	store JanitorStore
	cfg   JanitorConfig
	now   func() time.Time

	stop chan struct{}
	done chan struct{}
	once sync.Once
}

func NewJanitor(store JanitorStore, cfg JanitorConfig) *Janitor {
	return &Janitor{store: store, cfg: cfg, now: time.Now, stop: make(chan struct{}), done: make(chan struct{})}
}

// RunOnce performs one clean-up pass.
func (j *Janitor) RunOnce(ctx context.Context) {
	log := logger.FromContext(ctx).With("component", "janitor")
	now := j.now().UTC()
	if n, err := j.store.PurgeRefreshTokens(ctx, now.Add(-j.cfg.TokenRetention)); err != nil {
		log.Error("purge refresh tokens", "err", err)
	} else if n > 0 {
		log.Info("deleted old refresh tokens", "count", n)
	}
	if j.cfg.AuditRetention > 0 {
		if n, err := j.store.PurgeAudit(ctx, now.Add(-j.cfg.AuditRetention)); err != nil {
			log.Error("purge audit log", "err", err)
		} else if n > 0 {
			log.Info("deleted old audit entries", "count", n)
		}
	}
}

// Serve runs until Shutdown is called. It fits the lifecycle manager's Server hook.
func (j *Janitor) Serve() error {
	defer close(j.done)
	log := logger.FromContext(context.Background()).With("component", "janitor")
	log.Info("janitor started", "interval", j.cfg.Interval.String())
	defer log.Info("janitor stopped")
	t := time.NewTicker(j.cfg.Interval)
	defer t.Stop()
	for {
		select {
		case <-j.stop:
			return nil
		case <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			j.RunOnce(ctx)
			cancel()
		}
	}
}

// Shutdown stops Serve and waits for a running pass to finish or ctx to expire.
func (j *Janitor) Shutdown(ctx context.Context) error {
	j.once.Do(func() { close(j.stop) })
	select {
	case <-j.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
