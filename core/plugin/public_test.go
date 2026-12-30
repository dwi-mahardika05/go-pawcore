package core

import "testing"

func TestPublicRest(t *testing.T) {
	for _, ok := range []string{"articles", "articles/halo-dunia", "articles/"} {
		if !publicRest.MatchString(ok) {
			t.Errorf("rejected %q", ok)
		}
	}
	for _, bad := range []string{"", "../articles", "articles/..", "a//b", "%2e%2e/x", `a\b`, "a.b"} {
		if publicRest.MatchString(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
}
