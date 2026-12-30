package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func serve(h http.Handler, method, origin string, extra map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/pages", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCORS(t *testing.T) {
	reached := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached++; w.WriteHeader(http.StatusOK) })
	h := CORS([]string{"https://admin.example.com/", "HTTP://localhost:5173"})(next)

	t.Run("allowed origin gets the header", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "https://admin.example.com", nil)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.example.com" {
			t.Fatalf("allow-origin = %q", got)
		}
		if rec.Header().Get("Access-Control-Allow-Credentials") != "" {
			t.Fatal("credentials must never be allowed")
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d", rec.Code)
		}
	})

	t.Run("origin match ignores case and a trailing slash in the config", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "http://localhost:5173", nil)
		if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
			t.Fatalf("headers: %v", rec.Header())
		}
	})

	t.Run("other origin gets nothing but still reaches the route", func(t *testing.T) {
		before := reached
		rec := serve(h, http.MethodGet, "https://evil.example.net", nil)
		if rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("must not allow an unlisted origin")
		}
		if reached != before+1 {
			t.Fatal("request should pass through")
		}
	})

	t.Run("a prefix of an allowed origin is not allowed", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "https://admin.example.com.evil.net", nil)
		if rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("must compare the whole origin")
		}
	})

	t.Run("preflight is answered without reaching the route", func(t *testing.T) {
		before := reached
		rec := serve(h, http.MethodOptions, "https://admin.example.com", map[string]string{
			"Access-Control-Request-Method":  "PUT",
			"Access-Control-Request-Headers": "authorization,content-type",
		})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status %d", rec.Code)
		}
		if reached != before {
			t.Fatal("preflight must not reach the route")
		}
		for k, want := range map[string]string{
			"Access-Control-Allow-Origin":  "https://admin.example.com",
			"Access-Control-Allow-Methods": "GET, POST, PUT, PATCH, DELETE, OPTIONS",
			"Access-Control-Allow-Headers": "Authorization, Content-Type",
			"Access-Control-Max-Age":       "600",
		} {
			if got := rec.Header().Get(k); got != want {
				t.Errorf("%s = %q, want %q", k, got, want)
			}
		}
	})

	t.Run("preflight from an unlisted origin is not answered", func(t *testing.T) {
		before := reached
		rec := serve(h, http.MethodOptions, "https://evil.example.net", map[string]string{"Access-Control-Request-Method": "GET"})
		if rec.Header().Get("Access-Control-Allow-Origin") != "" || reached != before+1 {
			t.Fatal("unlisted origin must get no CORS answer")
		}
	})

	t.Run("no Origin header means no CORS headers", func(t *testing.T) {
		rec := serve(h, http.MethodGet, "", nil)
		if rec.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("same-origin and non-browser calls get no headers")
		}
		if rec.Header().Get("Vary") != "Origin" {
			t.Fatalf("vary = %q", rec.Header().Get("Vary"))
		}
	})
}

func TestCORSWildcard(t *testing.T) {
	h := CORS([]string{"*"})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	rec := serve(h, http.MethodGet, "https://anything.example", nil)
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("headers: %v", rec.Header())
	}
}

func TestCORSDisabled(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})
	h := CORS(nil)(next)
	rec := serve(h, http.MethodGet, "https://admin.example.com", nil)
	if len(rec.Header()) != 0 {
		t.Fatalf("disabled CORS must add nothing, got %v", rec.Header())
	}
}
