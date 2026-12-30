package media_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dwi-mahardika05/go-pawcore/core/media"
	"github.com/dwi-mahardika05/go-pawcore/external/fileservice"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

type noAudit struct{}

func (noAudit) Record(context.Context, string, string, string, string, map[string]any) {}

// The whole flow against a fake file service: publish folder, upload, complete.
func TestUploadImage(t *testing.T) {
	var calls []string
	var stored string
	var base string
	secret := strings.Repeat("s", 32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.URL.Path != "/storage" {
			checkToken(t, r.Header.Get("Authorization"), secret)
		}
		switch {
		case r.URL.Path == "/storage":
			if r.Header.Get("Authorization") != "" {
				t.Error("token leaked to storage")
			}
			f, _, err := r.FormFile("file")
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(f)
			stored = string(b)
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/v1/buckets/missing":
			w.WriteHeader(http.StatusNotFound)
		case r.URL.Path == "/api/v1/uploads":
			_, _ = w.Write([]byte(`{"data":{"upload_id":"u1","mode":"single","post":{"url":"` + base + `/storage","fields":{"key":"k"}}}}`))
		case strings.HasSuffix(r.URL.Path, "/complete"):
			_, _ = w.Write([]byte(`{"data":{"public_url":"https://s3.test/pub/landing/x.png"}}`))
		default:
			_, _ = w.Write([]byte(`{"data":{}}`))
		}
	}))
	defer srv.Close()
	base = srv.URL

	s := media.NewService(fileservice.New(srv.URL, "pawcore", secret), noAudit{}, media.Config{PublicBucket: "pub"})
	png := "\x89PNG\r\n\x1a\nxxxx"
	admin := user.Principal{UserID: "a", Permissions: []string{"setting:manage"}}
	u, err := s.UploadImage(context.Background(), admin, "Foto Kantor.PNG", []byte(png))
	if err != nil {
		t.Fatal(err)
	}
	if u != "https://s3.test/pub/landing/x.png" || stored != png {
		t.Fatalf("url %q stored %q", u, stored)
	}
	upload := "POST /api/v1/uploads,POST /storage,POST /api/v1/uploads/u1/complete"
	want := "GET /api/v1/buckets/pub,PUT /api/v1/buckets/pub/public-folders," + upload + "," + upload // .keep, image
	if got := strings.Join(calls, ","); got != want {
		t.Fatalf("calls: %s", got)
	}
	// A missing bucket is reported, never created.
	calls = nil
	other := media.NewService(fileservice.New(srv.URL, "pawcore", secret), noAudit{}, media.Config{PublicBucket: "missing"})
	if _, err := other.UploadImage(context.Background(), admin, "a.png", []byte(png)); err == nil || strings.Join(calls, ",") != "GET /api/v1/buckets/missing" {
		t.Fatalf("missing bucket: %v %v", err, calls)
	}
	if _, err := s.UploadImage(context.Background(), admin, "a.svg", []byte("<svg/>")); err == nil {
		t.Error("accepted a non-image")
	}
	if _, err := s.UploadImage(context.Background(), user.Principal{}, "a.png", []byte(png)); err == nil {
		t.Error("accepted without permission")
	}
}

// checkToken verifies what the file service checks: signature, issuer, audience and lifetime.
func checkToken(t *testing.T, header, secret string) {
	t.Helper()
	parts := strings.Split(strings.TrimPrefix(header, "Bearer "), ".")
	if len(parts) != 3 {
		t.Fatalf("not a JWT: %q", header)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) != parts[2] {
		t.Fatal("bad signature")
	}
	var c struct {
		Iss, Aud, Sub string
		Iat, Exp      int64
	}
	b, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if err := json.Unmarshal(b, &c); err != nil || c.Iss != "pawcore" || c.Aud != "file-service" || c.Sub == "" || c.Exp-c.Iat > 3600 {
		t.Fatalf("claims: %s", b)
	}
}
