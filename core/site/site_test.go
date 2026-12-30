package core

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/model/paging"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

type fakeStore struct {
	Store
	settings            []model.Setting
	updated             map[string]string
	replaced            []model.MenuItem
	messages            int
	sent                int
	gotLimit, gotOffset int
}

func (f *fakeStore) ListSettings(context.Context, bool) ([]model.Setting, error) {
	return f.settings, nil
}
func (f *fakeStore) UpdateSettings(_ context.Context, v map[string]string, _ string) ([]model.Setting, error) {
	f.updated = v
	return f.settings, nil
}
func (f *fakeStore) ReplaceMenu(_ context.Context, loc string, items []model.MenuItem, _ string) (model.Menu, error) {
	f.replaced = items
	return model.Menu{Location: loc, Items: items}, nil
}
func (f *fakeStore) Menus(context.Context) ([]model.Menu, error) {
	return []model.Menu{{Location: "header", Items: []model.MenuItem{
		{Label: "a", IsActive: true, Children: []model.MenuItem{{Label: "x", IsActive: false}, {Label: "y", IsActive: true}}},
		{Label: "b", IsActive: false},
	}}}, nil
}
func (f *fakeStore) CountMessagesSince(context.Context, string, time.Time) (int, error) {
	return f.messages, nil
}
func (f *fakeStore) CreateMessage(context.Context, model.Message) error { f.sent++; return nil }
func (f *fakeStore) ListMessages(_ context.Context, _ string, limit, offset int) ([]model.Message, int, int, error) {
	f.gotLimit, f.gotOffset = limit, offset
	return nil, 45, 7, nil
}

type noAudit struct{ n int }

func (a *noAudit) Record(context.Context, string, string, string, string, map[string]any) { a.n++ }

var (
	admin  = user.Principal{UserID: "a", Permissions: []string{"setting:manage", "message:manage"}}
	nobody = user.Principal{UserID: "n"}
)

func newSvc(f *fakeStore) (*Service, *noAudit) {
	a := &noAudit{}
	return NewService(f, a, Config{ContactPerHour: 2}), a
}

func TestSettingsValidation(t *testing.T) {
	f := &fakeStore{settings: []model.Setting{
		{Key: "site_name", InputType: "text"}, {Key: "social_x", InputType: "url"}, {Key: "contact_email", InputType: "email"},
	}}
	s, audit := newSvc(f)
	ctx := context.Background()
	if _, err := s.UpdateSettings(ctx, nobody, map[string]string{"site_name": "x"}); !errors.Is(err, constants.ErrForbidden) {
		t.Fatal("needs setting:manage", err)
	}
	for _, v := range []map[string]string{
		{"nope": "x"}, {"social_x": "javascript:alert(1)"}, {"contact_email": "not-an-email"},
		{"site_name": strings.Repeat("a", 2001)}, {},
	} {
		if _, err := s.UpdateSettings(ctx, admin, v); !errors.Is(err, constants.ErrInvalid) {
			t.Errorf("%v should be invalid, got %v", v, err)
		}
	}
	if _, err := s.UpdateSettings(ctx, admin, map[string]string{"site_name": " Toko ", "social_x": "https://x.com/a", "contact_email": ""}); err != nil {
		t.Fatal(err)
	}
	if f.updated["site_name"] != "Toko" || audit.n != 1 {
		t.Fatalf("%v audit=%d", f.updated, audit.n)
	}
}

func TestMenus(t *testing.T) {
	f := &fakeStore{}
	s, _ := newSvc(f)
	ctx := context.Background()
	bad := [][]model.MenuItem{
		{{Label: "x", URL: "javascript:alert(1)"}},
		{{Label: "x", URL: "//evil.com"}},
		{{Label: "", URL: "/a"}},
		{{Label: "a", URL: "/a", Children: []model.MenuItem{{Label: "b", URL: "/b", Children: []model.MenuItem{{Label: "c", URL: "/c"}}}}}},
	}
	for i, items := range bad {
		if _, err := s.SetMenu(ctx, admin, "header", items); !errors.Is(err, constants.ErrInvalid) {
			t.Errorf("case %d: %v", i, err)
		}
	}
	if _, err := s.SetMenu(ctx, admin, "sidebar", nil); !errors.Is(err, constants.ErrInvalid) {
		t.Error("unknown location")
	}
	if _, err := s.SetMenu(ctx, admin, "header", []model.MenuItem{{Label: " Home ", URL: " / ", IsActive: true}}); err != nil || f.replaced[0].Label != "Home" {
		t.Fatal(err, f.replaced)
	}
	pub, _ := s.PublicMenus(ctx)
	if len(pub[0].Items) != 1 || len(pub[0].Items[0].Children) != 1 || pub[0].Items[0].Children[0].Label != "y" {
		t.Fatalf("inactive items must be hidden: %+v", pub)
	}
	if _, err := s.Menus(ctx, nobody); !errors.Is(err, constants.ErrForbidden) {
		t.Fatal("admin menus need setting:manage")
	}
}

func TestContact(t *testing.T) {
	f := &fakeStore{}
	s, _ := newSvc(f)
	ctx := context.Background()
	good := ContactInput{Name: "Budi", Email: "budi@example.com", Message: "Halo dunia", IP: "203.0.113.5"}
	if err := s.SubmitContact(ctx, good); err != nil || f.sent != 1 {
		t.Fatal(err)
	}
	for _, in := range []ContactInput{
		{Email: good.Email, Message: good.Message}, {Name: "B", Email: "x", Message: good.Message}, {Name: "B", Email: good.Email, Message: "hi"},
	} {
		if err := s.SubmitContact(ctx, in); !errors.Is(err, constants.ErrInvalid) {
			t.Errorf("%+v: %v", in, err)
		}
	}
	f.messages = 2
	if err := s.SubmitContact(ctx, good); !errors.Is(err, constants.ErrRateLimited) {
		t.Fatalf("limit of 2/hour: %v", err)
	}
}

func TestListMessagesPaging(t *testing.T) {
	f := &fakeStore{}
	s, _ := newSvc(f)
	l, err := s.ListMessages(context.Background(), admin, "unread", paging.Query{Page: 3, Limit: 20})
	if err != nil || f.gotLimit != 20 || f.gotOffset != 40 || l.Total != 45 || l.Unread != 7 || l.TotalPages() != 3 {
		t.Fatalf("%+v %v limit=%d off=%d", l, err, f.gotLimit, f.gotOffset)
	}
	if _, err := s.ListMessages(context.Background(), admin, "bogus", paging.Query{}); !errors.Is(err, constants.ErrInvalid) {
		t.Fatal("status")
	}
	if _, err := s.ListMessages(context.Background(), nobody, "", paging.Query{}); !errors.Is(err, constants.ErrForbidden) {
		t.Fatal("perm")
	}
}
