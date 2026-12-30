//go:build integration

// Runs the real migrations and drives the HTTP API through the router against PostgreSQL.
//
//	TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/pawtest?sslmode=disable \
//	  go test -tags integration ./server/...
//
// It resets the schema first, so point it at a throwaway database.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	cfg "github.com/dwi-mahardika05/go-pawcore/config"
	pagecore "github.com/dwi-mahardika05/go-pawcore/core/page"
	sitecore "github.com/dwi-mahardika05/go-pawcore/core/site"
	core "github.com/dwi-mahardika05/go-pawcore/core/user"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
	httpx "github.com/dwi-mahardika05/go-pawcore/handler"
	"github.com/dwi-mahardika05/go-pawcore/handler/middleware"
	pageHttpx "github.com/dwi-mahardika05/go-pawcore/handler/page"
	siteHttpx "github.com/dwi-mahardika05/go-pawcore/handler/site"
	userHttpx "github.com/dwi-mahardika05/go-pawcore/handler/user"
	model "github.com/dwi-mahardika05/go-pawcore/model/user"
	pagerepo "github.com/dwi-mahardika05/go-pawcore/repository/page"
	siterepo "github.com/dwi-mahardika05/go-pawcore/repository/site"
	repo "github.com/dwi-mahardika05/go-pawcore/repository/user"
)

// fakeAuth lets the test choose the caller with the bearer token: "admin" or "nobody".
type fakeAuth struct{}

func (fakeAuth) Authenticate(_ context.Context, token string) (model.Principal, error) {
	if token == "admin" {
		return model.Principal{UserID: "00000000-0000-4000-8000-000000002001", Permissions: []string{
			"user:list", "user:read", "role:read", "role:manage", "role:assign", "setting:manage", "message:manage", "page:manage"}}, nil
	}
	return model.Principal{UserID: "nobody"}, nil
}

func setup(t *testing.T) http.Handler {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	rw, err := dbx.NewReaderWriter(ctx, url, "", dbx.DefaultPool())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rw.Close(ctx) })
	if _, err := rw.Writer.ExecContext(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if n, err := dbx.Migrate(ctx, url); err != nil || n < 7 {
		t.Fatalf("migrate: %d %v", n, err)
	}

	userStore := repo.NewStore(rw)
	audit := core.NewAuditor(userStore)
	sc := sitecore.NewService(siterepo.NewStore(rw), audit, sitecore.Config{ContactPerHour: 3})
	pc := pagecore.NewService(pagerepo.NewStore(rw), audit)
	guards := httpx.NewGuards(fakeAuth{})
	_ = middleware.Authenticate

	r := httpx.NewRouter(false)
	httpx.RegisterHandler(r, nil,
		userHttpx.NewUserHandler(core.NewUserService(userStore, audit), guards),
		userHttpx.NewRoleHandler(core.NewRoleService(userStore, audit), guards),
		siteHttpx.NewSettingHandler(sc, guards), siteHttpx.NewMenuHandler(sc, guards), siteHttpx.NewMessageHandler(sc, guards),
		pageHttpx.NewPageHandler(pc, guards),
	)
	_ = cfg.Config{}
	return r
}

func call(t *testing.T, h http.Handler, method, path, token, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.RemoteAddr = "203.0.113.9:1000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func want(t *testing.T, got, expect int, body map[string]any) {
	t.Helper()
	if got != expect {
		t.Fatalf("status %d, want %d: %v", got, expect, body)
	}
}

func TestAPI(t *testing.T) {
	h := setup(t)

	// ---- users / roles / permissions are paged
	code, b := call(t, h, "GET", "/api/v1/users?page=1&limit=1", "admin", "")
	want(t, code, 200, b)
	if b["total"] != 1.0 || b["limit"] != 1.0 || b["total_pages"] != 1.0 || b["has_next"] != false || len(b["items"].([]any)) != 1 {
		t.Fatalf("users: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/users?page=2&limit=1", "admin", "")
	want(t, code, 200, b)
	if len(b["items"].([]any)) != 0 || b["has_prev"] != true {
		t.Fatalf("users page 2: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/users?limit=x", "admin", "")
	want(t, code, 400, b)
	code, b = call(t, h, "GET", "/api/v1/users", "nobody", "")
	want(t, code, 403, b)
	code, b = call(t, h, "GET", "/api/v1/roles?limit=1&page=2", "admin", "")
	want(t, code, 200, b)
	roles := b["items"].([]any)
	if b["total"] != 2.0 || len(roles) != 1 || roles[0].(map[string]any)["name"] != "user" {
		t.Fatalf("roles: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/roles", "admin", "")
	adm := b["items"].([]any)[0].(map[string]any)
	if adm["name"] != "admin" || len(adm["permissions"].([]any)) != 9 || len(b["items"].([]any)[1].(map[string]any)["permissions"].([]any)) != 0 {
		t.Fatalf("role permissions: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/permissions?limit=4&page=2", "admin", "")
	want(t, code, 200, b)
	if b["total"] != 9.0 || len(b["items"].([]any)) != 4 || b["total_pages"] != 3.0 {
		t.Fatalf("permissions: %v", b)
	}

	// ---- settings and menus
	code, b = call(t, h, "GET", "/api/v1/public/settings", "", "")
	want(t, code, 200, b)
	if len(b["items"].([]any)) != 21 {
		t.Fatalf("public settings: %v", b)
	}
	code, b = call(t, h, "PUT", "/api/v1/settings", "nobody", `{"values":{"site_name":"x"}}`)
	want(t, code, 403, b)
	code, b = call(t, h, "PUT", "/api/v1/settings", "admin", `{"values":{"social_x":"javascript:alert(1)"}}`)
	want(t, code, 400, b)
	code, b = call(t, h, "PUT", "/api/v1/settings", "admin", `{"values":{"site_name":"Toko Kopi","hero_cta_url":"/produk"}}`)
	want(t, code, 200, b)
	if !strings.Contains(toJSON(b), `"Toko Kopi"`) || !strings.Contains(toJSON(b), `"/produk"`) {
		t.Fatalf("settings not saved/returned: %v", b)
	}
	code, b = call(t, h, "PUT", "/api/v1/menus/header", "admin",
		`{"items":[{"label":"Beranda","url":"/"},{"label":"Produk","url":"/produk","children":[{"label":"Kopi","url":"/produk/kopi"},{"label":"Hidden","url":"/h","is_active":false}]},{"label":"Off","url":"/off","is_active":false}]}`)
	want(t, code, 200, b)
	items := b["items"].([]any)
	if len(items) != 3 || len(items[1].(map[string]any)["children"].([]any)) != 2 {
		t.Fatalf("menu: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/public/menus", "", "")
	want(t, code, 200, b)
	hdr := b["items"].([]any)[0].(map[string]any)["items"].([]any)
	if len(hdr) != 2 || len(hdr[1].(map[string]any)["children"].([]any)) != 1 {
		t.Fatalf("public menu must hide inactive items: %v", b)
	}
	code, b = call(t, h, "PUT", "/api/v1/menus/header", "admin", `{"items":[{"label":"x","url":"//evil.com"}]}`)
	want(t, code, 400, b)

	// ---- contact form, rate limit, inbox
	form := `{"name":"Budi","email":"budi@example.com","subject":"Halo","message":"Pesan percobaan"}`
	for i := 0; i < 3; i++ {
		code, b = call(t, h, "POST", "/api/v1/public/contact", "", form)
		want(t, code, 204, b)
	}
	code, b = call(t, h, "POST", "/api/v1/public/contact", "", form)
	want(t, code, 429, b)
	code, b = call(t, h, "POST", "/api/v1/public/contact", "", `{"name":"","email":"x","message":"y"}`)
	want(t, code, 400, b)
	code, b = call(t, h, "GET", "/api/v1/messages?limit=2", "admin", "")
	want(t, code, 200, b)
	if b["total"] != 3.0 || b["unread"] != 3.0 || len(b["items"].([]any)) != 2 || b["has_next"] != true {
		t.Fatalf("messages: %v", b)
	}
	id := b["items"].([]any)[0].(map[string]any)["id"].(string)
	code, b = call(t, h, "PATCH", "/api/v1/messages/"+id, "admin", `{}`)
	want(t, code, 400, b)
	code, b = call(t, h, "PATCH", "/api/v1/messages/"+id, "admin", `{"read":true}`)
	want(t, code, 200, b)
	code, b = call(t, h, "GET", "/api/v1/messages?status=unread", "admin", "")
	if b["total"] != 2.0 || b["unread"] != 2.0 {
		t.Fatalf("unread filter: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/messages?status=read", "admin", "")
	if b["total"] != 1.0 {
		t.Fatalf("read filter: %v", b)
	}
	code, b = call(t, h, "DELETE", "/api/v1/messages/"+id, "admin", "")
	want(t, code, 204, b)
	code, b = call(t, h, "DELETE", "/api/v1/messages/"+id, "admin", "")
	want(t, code, 404, b)

	// ---- pages
	code, b = call(t, h, "GET", "/api/v1/public/pages/tentang-kami", "", "")
	want(t, code, 200, b)
	if b["content_html"] != "<p>Halaman ini bisa diubah dari panel admin.</p>" || b["id"] != nil {
		t.Fatalf("public page: %v", b)
	}
	doc := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Isi <script>"}]}]}`
	code, b = call(t, h, "POST", "/api/v1/pages", "admin", `{"title":"Kebijakan Privasi","content_json":`+doc+`,"seo":{"title":"Privasi"}}`)
	want(t, code, 201, b)
	pid := b["id"].(string)
	if b["slug"] != "kebijakan-privasi" || b["status"] != "draft" || b["content_html"] != "<p>Isi &lt;script&gt;</p>" {
		t.Fatalf("created: %v", b)
	}
	if cj, _ := b["content_json"].(map[string]any); cj["type"] != "doc" {
		t.Fatalf("content_json must be an object: %v", b["content_json"])
	}
	code, b = call(t, h, "POST", "/api/v1/pages", "admin", `{"title":"Dup","slug":"kebijakan-privasi"}`)
	want(t, code, 409, b)
	if b["code"] != "slug_taken" {
		t.Fatal(b)
	}
	code, b = call(t, h, "GET", "/api/v1/public/pages/kebijakan-privasi", "", "")
	want(t, code, 404, b) // still a draft
	code, b = call(t, h, "PUT", "/api/v1/pages/"+pid, "admin", `{"title":"Kebijakan Privasi","status":"published","content_json":`+doc+`}`)
	want(t, code, 200, b)
	code, b = call(t, h, "GET", "/api/v1/public/pages/kebijakan-privasi", "", "")
	want(t, code, 200, b)
	code, b = call(t, h, "GET", "/api/v1/public/pages?limit=1", "", "")
	want(t, code, 200, b)
	if b["total"] != 2.0 || b["total_pages"] != 2.0 || b["items"].([]any)[0].(map[string]any)["content_html"] != nil {
		t.Fatalf("public list: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/pages?status=draft", "admin", "")
	want(t, code, 200, b)
	if b["total"] != 0.0 {
		t.Fatalf("drafts: %v", b)
	}
	code, b = call(t, h, "GET", "/api/v1/pages", "nobody", "")
	want(t, code, 403, b)
	code, b = call(t, h, "DELETE", "/api/v1/pages/"+pid, "admin", "")
	want(t, code, 204, b)
	code, b = call(t, h, "GET", "/api/v1/pages/"+pid, "admin", "")
	want(t, code, 404, b)
	// the slug of a deleted page can be used again
	code, b = call(t, h, "POST", "/api/v1/pages", "admin", `{"title":"Baru","slug":"kebijakan-privasi"}`)
	want(t, code, 201, b)

	// every write above left an audit trail
	var n int
	rw, _ := dbx.NewReaderWriter(context.Background(), os.Getenv("TEST_DATABASE_URL"), "", dbx.DefaultPool())
	defer rw.Close(context.Background())
	_ = rw.Writer.QueryRowContext(context.Background(), `SELECT count(*) FROM audit_logs WHERE action IN ('settings.update','menu.update','page.create','page.update','page.delete','message.delete')`).Scan(&n)
	if n != 7 {
		t.Fatalf("audit entries: %d", n)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
