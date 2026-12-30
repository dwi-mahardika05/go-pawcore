package core

import (
	"context"

	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	"github.com/dwi-mahardika05/go-paw-kit/logger"
)

// Auditor records security-relevant events in the audit log.
type Auditor interface {
	// Record never fails the caller: a failing audit write is logged and swallowed.
	Record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any)
}

type storeAuditor struct{ store AuditStore }

func NewAuditor(store AuditStore) Auditor { return storeAuditor{store: store} }

func (a storeAuditor) Record(ctx context.Context, actorID, action, entityType, entityID string, meta map[string]any) {
	err := a.store.RecordAudit(ctx, model.AuditEntry{
		ActorID: actorID, Action: action, EntityType: entityType, EntityID: entityID, Metadata: meta,
	})
	if err != nil {
		logger.FromContext(ctx).Error("audit write failed", "component", "audit", "action", action, "err", err)
	}
}
