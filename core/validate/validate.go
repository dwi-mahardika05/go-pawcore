// Package validate holds the input checks that more than one core module needs (site, page).
// Every failure is a constants.ErrInvalid with a message that is safe to show to the user.
package validate

import (
	"fmt"
	"net/mail"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dwi-mahardika05/go-pawcore/constants"
)

// Invalid wraps msg in constants.ErrInvalid.
func Invalid(msg string) error { return fmt.Errorf("%w: %s", constants.ErrInvalid, msg) }

// MaxLen fails when v has more than max characters (runes, not bytes).
func MaxLen(name, v string, max int) error {
	if utf8.RuneCountInString(v) > max {
		return Invalid(fmt.Sprintf("%s is too long (max %d characters)", name, max))
	}
	return nil
}

// Clip cuts s to at most max characters.
func Clip(s string, max int) string {
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

// Link reports whether raw is a link that is safe to render in an href or src. It accepts:
//
//   - a site path ("/blog"), but not a protocol-relative one ("//host") or one with a backslash
//     (browsers read "/\host" as "//host");
//   - a "#anchor", when allowAnchor is set;
//   - an absolute URL whose scheme is in schemes ("http", "https", "mailto", "tel").
//
// Anything with control characters or longer than 500 bytes is refused.
func Link(raw string, allowAnchor bool, schemes ...string) bool {
	if raw == "" || len(raw) > 500 || strings.ContainsRune(raw, '\\') || strings.ContainsFunc(raw, unicode.IsControl) {
		return false
	}
	if strings.HasPrefix(raw, "/") {
		return !strings.HasPrefix(raw, "//")
	}
	if strings.HasPrefix(raw, "#") {
		return allowAnchor
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	for _, s := range schemes {
		if scheme != s {
			continue
		}
		if scheme == "http" || scheme == "https" {
			return u.Host != ""
		}
		return u.Opaque != "" || u.Path != ""
	}
	return false
}

// Email reports whether v is a plain address such as "a@b.com" (no "Name <a@b.com>" form).
func Email(v string) (string, bool) {
	addr, err := mail.ParseAddress(strings.TrimSpace(v))
	if err != nil || len(addr.Address) > 255 || !strings.EqualFold(addr.Address, strings.TrimSpace(v)) {
		return "", false
	}
	return strings.ToLower(addr.Address), true
}
