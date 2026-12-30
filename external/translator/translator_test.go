package translator

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTranslate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "Key secret" || !strings.Contains(string(b), `say \"hi\"`) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"translations":[{"text":"halo"}]}`))
	}))
	defer srv.Close()
	got, err := Translate(context.Background(), Config{URL: srv.URL, APIKey: "secret",
		Headers: map[string]string{"Authorization": "Key {{api_key}}"},
		Body:    `{"text":["{{text}}"]}`, ResponsePath: "translations.0.text"}, `say "hi"`, "en", "id")
	if err != nil || got != "halo" {
		t.Fatal(got, err)
	}
}
