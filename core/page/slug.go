package core

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/dwi-mahardika05/go-pawcore/constants"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
)

// reservedSlugs would collide with fixed routes of the landing page, or with the blog that now
// runs as its own service on the same domain (blog, kategori, tag, search, cari, rss, feed).
var reservedSlugs = map[string]bool{
	"blog": true, "kategori": true, "tag": true, "kontak": true, "search": true, "cari": true,
	"admin": true, "api": true, "sitemap": true, "rss": true, "feed": true,
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify lowercases, maps the accents it knows, and joins the words with "-".
func Slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		switch {
		case r < unicode.MaxASCII:
			b.WriteRune(r)
		case strings.ContainsRune("àáâãäå", r):
			b.WriteByte('a')
		case strings.ContainsRune("èéêë", r):
			b.WriteByte('e')
		case strings.ContainsRune("ìíîï", r):
			b.WriteByte('i')
		case strings.ContainsRune("òóôõö", r):
			b.WriteByte('o')
		case strings.ContainsRune("ùúûü", r):
			b.WriteByte('u')
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(nonSlug.ReplaceAllString(b.String(), "-"), "-")
	if len(out) > 120 {
		out = strings.Trim(out[:120], "-")
	}
	return out
}

// explicitSlug validates a slug typed by the user: it must already be in slug form.
func explicitSlug(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if Slugify(s) != s {
		return "", validate.Invalid("slug may only contain lowercase letters, digits and '-'")
	}
	return s, nil
}

// uniqueSlug returns base, or base-2, base-3, ... until exists reports false.
func uniqueSlug(base string, exists func(string) (bool, error)) (string, error) {
	if base == "" {
		base = "page"
	}
	for i := 1; i <= 50; i++ {
		cand := base
		if i > 1 {
			cand = fmt.Sprintf("%s-%d", base, i)
		}
		taken, err := exists(cand)
		if err != nil {
			return "", err
		}
		if !taken {
			return cand, nil
		}
	}
	return "", constants.ErrSlugTaken
}
