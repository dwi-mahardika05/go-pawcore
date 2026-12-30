package core

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/core/acl"
	"github.com/dwi-mahardika05/go-pawcore/core/blocks"
	"github.com/dwi-mahardika05/go-pawcore/core/validate"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
	user "github.com/dwi-mahardika05/go-pawcore/model/user"
)

const maxSettingLen = 2000

// layouts are the home page layouts the landing page implements.
var layouts = map[string]bool{"classic": true, "centered": true, "cover": true, "minimal": true, "fullcover": true}

var (
	// a Google Fonts family name; the characters cannot break out of a URL or a CSS string
	fontRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ]{0,59}$`)
	phoneRe    = regexp.MustCompile(`^[1-9][0-9]{7,14}$`)
	locationRe = regexp.MustCompile(`^(-?[0-9]{1,2}(\.[0-9]+)?),(-?[0-9]{1,3}(\.[0-9]+)?)$`)
)

// themes are the colour themes the landing page ships with (its utils/themes.ts).
var themes = map[string]bool{"default": true, "ink-wash": true, "neutral-elegance": true, "jade-pebble": true,
	"woodland": true, "vichy": true, "amber-walnut": true, "rose-quartz": true, "freshly-squeezed": true,
	"arctic": true, "sapphire": true, "lapis-velvet": true, "inked": true, "urban-nocturne": true}

// PublicSettings are the settings the landing page may read without signing in.
func (s *Service) PublicSettings(ctx context.Context) ([]model.Setting, error) {
	return s.store.ListSettings(ctx, true)
}

// Settings needs setting:manage and lists every setting, public or not.
func (s *Service) Settings(ctx context.Context, p user.Principal) ([]model.Setting, error) {
	if err := acl.Require(ctx, p, permSettingManage); err != nil {
		return nil, err
	}
	return s.store.ListSettings(ctx, false)
}

// UpdateSettings needs setting:manage. It changes the value of existing keys, checking each
// value against the input type of its setting (a "url" must be a safe link, an "email" an
// address, ...), and returns every setting as it is afterwards.
func (s *Service) UpdateSettings(ctx context.Context, p user.Principal, values map[string]string) ([]model.Setting, error) {
	if err := acl.Require(ctx, p, permSettingManage); err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, validate.Invalid("no values given")
	}
	current, err := s.store.ListSettings(ctx, false)
	if err != nil {
		return nil, err
	}
	types := make(map[string]string, len(current))
	for _, c := range current {
		types[c.Key] = c.InputType
	}
	clean := make(map[string]string, len(values))
	for k, v := range values {
		inputType, ok := types[k]
		if !ok {
			return nil, validate.Invalid(fmt.Sprintf("unknown setting %q", validate.Clip(k, 60)))
		}
		v = strings.TrimSpace(v)
		switch inputType {
		case "blocks": // JSON, longer than a plain setting
			v, err = blocks.Normalize(v)
		case "chrome":
			v, err = blocks.NormalizeChrome(v)
		case "background":
			v, err = blocks.NormalizeBackground(v)
		default:
			err = checkSetting(k, inputType, v)
		}
		if err != nil {
			return nil, err
		}
		clean[k] = v
	}
	// the full cover layout is nothing without its picture, whichever of the two is changing
	merged := func(key string) string {
		if v, ok := clean[key]; ok {
			return v
		}
		for _, c := range current {
			if c.Key == key {
				return c.Value
			}
		}
		return ""
	}
	_, a := clean["landing_layout"]
	_, b := clean["landing_cover_image"]
	if (a || b) && merged("landing_layout") == "fullcover" && merged("landing_cover_image") == "" {
		return nil, validate.Invalid("the full cover layout needs a cover image")
	}
	updated, err := s.store.UpdateSettings(ctx, clean, p.UserID)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(clean))
	for k := range clean {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s.record(ctx, p.UserID, "settings.update", "settings", "", map[string]any{"keys": keys})
	return updated, nil
}

// checkSetting validates a trimmed value against the input type of its setting. An empty value
// is always allowed: it clears the setting.
func checkSetting(key, inputType, v string) error {
	if err := validate.MaxLen(key, v, maxSettingLen); err != nil {
		return err
	}
	if v == "" {
		return nil
	}
	switch inputType {
	case "layout":
		if !layouts[v] {
			return validate.Invalid(key + " is not a known layout")
		}
	case "theme":
		if !themes[v] {
			return validate.Invalid(key + " is not a known theme")
		}
	case "font":
		if !fontRe.MatchString(v) {
			return validate.Invalid(key + " must be a Google Fonts name (letters, numbers and spaces)")
		}
	case "toggle":
		if v != "true" && v != "false" {
			return validate.Invalid(key + " must be true or false")
		}
	case "phone": // international form without "+", as wa.me wants it
		if !phoneRe.MatchString(v) {
			return validate.Invalid(key + " must be digits with the country code, e.g. 628123456789")
		}
	case "location":
		m := locationRe.FindStringSubmatch(v)
		if m == nil {
			return validate.Invalid(key + " must be latitude,longitude")
		}
		lat, _ := strconv.ParseFloat(m[1], 64)
		lng, _ := strconv.ParseFloat(m[3], 64)
		if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
			return validate.Invalid(key + " is outside the map")
		}
	case "url", "image":
		if !validate.Link(v, false, "http", "https") {
			return validate.Invalid(key + " must be a site path (/x) or an http(s) address")
		}
	case "email":
		if _, ok := validate.Email(v); !ok {
			return validate.Invalid(key + " must be an email address")
		}
	}
	return nil
}
