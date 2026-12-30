package repository

import (
	"context"
	"encoding/json"
	"time"

	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// AuditRepository covers the append-only audit_logs table.
type AuditRepository struct{ x *dbx.Executor }

func NewAuditRepository(x *dbx.Executor) *AuditRepository { return &AuditRepository{x: x} }

func (r *AuditRepository) RecordAudit(ctx context.Context, e model.AuditEntry) error {
	meta := []byte("{}")
	if e.Metadata != nil {
		b, err := json.Marshal(e.Metadata)
		if err != nil {
			return err
		}
		meta = b
	}
	_, err := r.x.Writer.ExecContext(ctx, r.x.Q(`INSERT INTO audit_logs (actor_id, action, entity_type, entity_id, metadata, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`),
		dbx.Nullable(e.ActorID), e.Action, e.EntityType, dbx.Nullable(e.EntityID), string(meta), time.Now().UTC())
	return err
}

func (r *AuditRepository) PurgeAudit(ctx context.Context, before time.Time) (int64, error) {
	return r.x.Purge(ctx, "audit_logs", "created_at < ?", before.UTC())
}
