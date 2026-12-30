package blocks

import (
	"strings"
	"testing"
)

func TestNormalizeChrome(t *testing.T) {
	got, err := NormalizeChrome(`{"type":"color","color":"#000000","opacity":0,"font":"Open Sans"}`)
	if err != nil || !strings.Contains(got, `"opacity":0`) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{`{"type":"x","opacity":1}`, `{"type":"theme","opacity":101}`, `{"type":"theme","opacity":1,"text":"red"}`, `{"type":"theme","opacity":1,"font":"a';b"}`} {
		if _, err := NormalizeChrome(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
