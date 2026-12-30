package validate

import "testing"

func TestLink(t *testing.T) {
	web := []string{"http", "https"}
	ok := []string{"/blog", "https://example.com/a?b=1", "http://example.com"}
	bad := []string{"", "//evil.com", `/\evil.com`, "javascript:alert(1)", "data:text/html,x", "https://", "ftp://x.com/a", "/a\nb", "#top"}
	for _, u := range ok {
		if !Link(u, false, web...) {
			t.Errorf("should accept %q", u)
		}
	}
	for _, u := range bad {
		if Link(u, false, web...) {
			t.Errorf("should refuse %q", u)
		}
	}
	if !Link("#top", true, web...) || !Link("mailto:a@b.com", false, "mailto") || !Link("tel:+62812", false, "tel") {
		t.Error("anchor / mailto / tel")
	}
}

func TestEmail(t *testing.T) {
	if e, ok := Email(" Budi@Example.com "); !ok || e != "budi@example.com" {
		t.Fatal(e, ok)
	}
	for _, v := range []string{"", "x", "Budi <b@x.com>"} {
		if _, ok := Email(v); ok {
			t.Errorf("should refuse %q", v)
		}
	}
}
