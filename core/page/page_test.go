package core

import (
	"context"
	"errors"
	"testing"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	model "github.com/dwi-mahardika05/go-pawcore/model/page"
	"github.com/dwi-mahardika05/go-pawcore/model/paging"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

type fakeStore struct {
	Store
	slugs   map[string]string // slug -> id
	created model.Page
	cur     model.Page
}

func (f *fakeStore) PageSlugExists(_ context.Context, slug, except string) (bool, error) {
	id, ok := f.slugs[slug]
	return ok && id != except, nil
}
func (f *fakeStore) CreatePage(_ context.Context, p model.Page, _ string) (model.Page, error) {
	f.created = p
	return p, nil
}
func (f *fakeStore) PageByID(context.Context, string) (model.Page, error) { return f.cur, nil }
func (f *fakeStore) UpdatePage(_ context.Context, p model.Page, _ string) (model.Page, error) {
	return p, nil
}
func (f *fakeStore) ListPages(_ context.Context, _, status string, limit, offset int) ([]model.Page, int, error) {
	return nil, 31, nil
}

type noAudit struct{}

func (noAudit) Record(context.Context, string, string, string, string, map[string]any) {}

var (
	editor = user.Principal{UserID: "e", Permissions: []string{"page:manage"}}
	nobody = user.Principal{UserID: "n"}
)

func TestCreatePage(t *testing.T) {
	f := &fakeStore{slugs: map[string]string{"tentang-kami": "x", "tentang-kami-2": "y"}}
	s := NewService(f, noAudit{})
	ctx := context.Background()

	if _, err := s.CreatePage(ctx, nobody, Input{Title: "A"}); !errors.Is(err, constants.ErrForbidden) {
		t.Fatal("needs page:manage")
	}
	pg, err := s.CreatePage(ctx, editor, Input{Title: "Tentang Kami", ContentJSON: `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Hai <b>"}]}]}`})
	if err != nil || pg.Slug != "tentang-kami-3" || pg.Status != model.StatusDraft || pg.ContentHTML != "<p>Hai &lt;b&gt;</p>" || pg.ID == "" {
		t.Fatalf("%+v %v", pg, err)
	}
	if _, err := s.CreatePage(ctx, editor, Input{Title: "A", Slug: "tentang-kami"}); !errors.Is(err, constants.ErrSlugTaken) {
		t.Fatalf("explicit taken slug: %v", err)
	}
	if _, err := s.CreatePage(ctx, editor, Input{Title: "A", Slug: "blog"}); !errors.Is(err, constants.ErrInvalid) {
		t.Fatalf("reserved slug: %v", err)
	}
	if pg, _ := s.CreatePage(ctx, editor, Input{Title: "Blog"}); pg.Slug != "blog-page" {
		t.Fatalf("reserved title slug: %q", pg.Slug)
	}
	bad := []Input{
		{Title: ""}, {Title: "A", Status: "archived"}, {Title: "A", Slug: "Bad Slug"}, {Title: "A", ContentJSON: "{nope"},
		{Title: "A", ContentJSON: `{"type":"paragraph"}`},
		{Title: "A", Seo: model.Seo{CanonicalURL: "javascript:x"}}, {Title: "A", Seo: model.Seo{OGImage: "//evil.com/x.png"}},
	}
	for i, in := range bad {
		if _, err := s.CreatePage(ctx, editor, in); !errors.Is(err, constants.ErrInvalid) {
			t.Errorf("case %d: %v", i, err)
		}
	}
}

func TestUpdateKeepsSlug(t *testing.T) {
	f := &fakeStore{slugs: map[string]string{"about": "p1"}, cur: model.Page{ID: "p1", Slug: "about"}}
	s := NewService(f, noAudit{})
	pg, err := s.UpdatePage(context.Background(), editor, "p1", Input{Title: "New title"})
	if err != nil || pg.Slug != "about" {
		t.Fatalf("%+v %v", pg, err)
	}
}

func TestListPages(t *testing.T) {
	s := NewService(&fakeStore{}, noAudit{})
	r, err := s.ListPages(context.Background(), editor, "page", "published", paging.Query{Limit: 10})
	if err != nil || r.Total != 31 || r.TotalPages() != 4 || r.Items == nil {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := s.ListPages(context.Background(), editor, "page", "x", paging.Query{}); !errors.Is(err, constants.ErrInvalid) {
		t.Fatal("status")
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Tentang Kami!": "tentang-kami", "  Café  Ünï ": "cafe-uni", "": ""} {
		if got := Slugify(in); got != want {
			t.Errorf("%q -> %q want %q", in, got, want)
		}
	}
}
