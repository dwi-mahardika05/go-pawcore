package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
)

// MessageRepository covers the contact_messages table.
type MessageRepository struct{ x *dbx.Executor }

func NewMessageRepository(x *dbx.Executor) *MessageRepository { return &MessageRepository{x: x} }

const messageCols = `id, name, email, subject, message, ip, is_read, created_at`

func scanMessage(row dbx.Scanner) (model.Message, error) {
	var m model.Message
	err := row.Scan(&m.ID, &m.Name, &m.Email, &m.Subject, &m.Body, &m.IP, &m.IsRead, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Message{}, constants.ErrNotFound
	}
	m.CreatedAt = m.CreatedAt.UTC()
	return m, err
}

func (r *MessageRepository) CreateMessage(ctx context.Context, m model.Message) error {
	_, err := r.x.Writer.ExecContext(ctx, r.x.Q(`INSERT INTO contact_messages (id, name, email, subject, message, ip, user_agent)
		VALUES (?, ?, ?, ?, ?, ?, ?)`), m.ID, m.Name, m.Email, m.Subject, m.Body, m.IP, m.UserAgent)
	return err
}

// CountMessagesSince reads from the primary: the rate limit must see a message sent a moment ago.
func (r *MessageRepository) CountMessagesSince(ctx context.Context, ip string, since time.Time) (int, error) {
	var n int
	err := r.x.Writer.QueryRowContext(ctx,
		r.x.Q(`SELECT count(*) FROM contact_messages WHERE ip = ? AND created_at >= ?`), ip, since).Scan(&n)
	return n, err
}

func (r *MessageRepository) ListMessages(ctx context.Context, status string, limit, offset int) ([]model.Message, int, int, error) {
	// One query for both counts; "read" is everything that is not unread.
	var all, unread int
	if err := r.x.Reader.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE NOT is_read)
		FROM contact_messages WHERE deleted_at IS NULL`).Scan(&all, &unread); err != nil {
		return nil, 0, 0, err
	}
	cond, total := ``, all
	switch status {
	case "read":
		cond, total = ` AND is_read`, all-unread
	case "unread":
		cond, total = ` AND NOT is_read`, unread
	}
	out := []model.Message{}
	if offset >= total {
		return out, total, unread, nil
	}
	rows, err := r.x.Reader.QueryContext(ctx, r.x.Q(`SELECT `+messageCols+` FROM contact_messages
		WHERE deleted_at IS NULL`+cond+` ORDER BY created_at DESC, id LIMIT ? OFFSET ?`), limit, offset)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, 0, 0, err
		}
		out = append(out, m)
	}
	return out, total, unread, rows.Err()
}

func (r *MessageRepository) SetMessageRead(ctx context.Context, id string, read bool) (model.Message, error) {
	return scanMessage(r.x.Writer.QueryRowContext(ctx, r.x.Q(`UPDATE contact_messages SET is_read = ?
		WHERE id = ? AND deleted_at IS NULL RETURNING `+messageCols), read, id))
}

func (r *MessageRepository) DeleteMessage(ctx context.Context, id, actorID string) error {
	return dbx.Affected(r.x.Writer.ExecContext(ctx, r.x.Q(`UPDATE contact_messages SET deleted_at = ?, deleted_by = ?
		WHERE id = ? AND deleted_at IS NULL`), time.Now().UTC(), dbx.Nullable(actorID), id))
}
