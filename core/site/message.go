package core

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	"github.com/dwi-mahardika05/go-pawcore/model/paging"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

// ContactInput is what the public contact form sends, plus where it came from.
type ContactInput struct {
	Name, Email, Subject, Message string
	IP, UserAgent                 string
}

// SubmitContact stores a message from the public contact form. It is public, so it validates
// everything and refuses an address that sends more than Config.ContactPerHour messages per hour
// (constants.ErrRateLimited).
func (s *Service) SubmitContact(ctx context.Context, in ContactInput) error {
	name, subject, body := strings.TrimSpace(in.Name), strings.TrimSpace(in.Subject), strings.TrimSpace(in.Message)
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return validate.Invalid("name is required (max 120 characters)")
	}
	email, ok := validate.Email(in.Email)
	if !ok {
		return validate.Invalid("a valid email is required")
	}
	if utf8.RuneCountInString(subject) > 200 {
		return validate.Invalid("subject is too long (max 200 characters)")
	}
	if n := utf8.RuneCountInString(body); n < 5 || n > 5000 {
		return validate.Invalid("message must be between 5 and 5000 characters")
	}
	if in.IP != "" {
		n, err := s.store.CountMessagesSince(ctx, in.IP, s.now().Add(-time.Hour))
		if err != nil {
			return err
		}
		if n >= s.cfg.ContactPerHour {
			return constants.ErrRateLimited
		}
	}
	return s.store.CreateMessage(ctx, model.Message{
		ID: uuid.NewString(), Name: name, Email: email, Subject: subject, Body: body,
		IP: validate.Clip(in.IP, 45), UserAgent: validate.Clip(in.UserAgent, 300),
	})
}

// MessageList is one page of contact messages plus the number of unread ones overall (for a
// badge), whatever the filter.
type MessageList struct {
	paging.Result[model.Message]
	Unread int
}

// ListMessages needs message:manage. status is "" (all), "read" or "unread".
func (s *Service) ListMessages(ctx context.Context, p user.Principal, status string, q paging.Query) (MessageList, error) {
	if err := acl.Require(ctx, p, permMessageManage); err != nil {
		return MessageList{}, err
	}
	if status != "" && status != "read" && status != "unread" {
		return MessageList{}, validate.Invalid("status must be read or unread")
	}
	q = q.Normalize()
	items, total, unread, err := s.store.ListMessages(ctx, status, q.Limit, q.Offset())
	if err != nil {
		return MessageList{}, err
	}
	return MessageList{Result: paging.NewResult(items, q, total), Unread: unread}, nil
}

// SetMessageRead needs message:manage.
func (s *Service) SetMessageRead(ctx context.Context, p user.Principal, id string, read bool) (model.Message, error) {
	if err := acl.Require(ctx, p, permMessageManage); err != nil {
		return model.Message{}, err
	}
	return s.store.SetMessageRead(ctx, id, read)
}

// DeleteMessage needs message:manage. The message is soft-deleted.
func (s *Service) DeleteMessage(ctx context.Context, p user.Principal, id string) error {
	if err := acl.Require(ctx, p, permMessageManage); err != nil {
		return err
	}
	if err := s.store.DeleteMessage(ctx, id, p.UserID); err != nil {
		return err
	}
	s.record(ctx, p.UserID, "message.delete", "message", id, nil)
	return nil
}
