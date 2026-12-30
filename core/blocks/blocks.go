// Package blocks validates the landing page appearance: components (slider, carousel, ...) and
// the background. The stored JSON is always re-encoded from these structs, so nothing the
// landing page does not know about reaches it.
package blocks

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/core/validate"
)

const (
	maxBlocks = 20
	maxItems  = 24
	// MaxBytes bounds the JSON of one list of components.
	MaxBytes = 200_000
)

var types = map[string]bool{"slider": true, "carousel": true, "gallery": true, "features": true, "cta": true, "text": true}

type Item struct {
	Image string `json:"image,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	URL   string `json:"url,omitempty"`
}

type Block struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Title       string `json:"title,omitempty"`
	Text        string `json:"text,omitempty"`
	ButtonLabel string `json:"button_label,omitempty"`
	ButtonURL   string `json:"button_url,omitempty"`
	Autoplay    bool   `json:"autoplay,omitempty"`
	Items       []Item `json:"items,omitempty"`
}

type Background struct {
	Type    string `json:"type"` // none | color | gradient | image
	Color   string `json:"color,omitempty"`
	Color2  string `json:"color2,omitempty"`
	Angle   int    `json:"angle,omitempty"`
	Image   string `json:"image,omitempty"`
	Overlay int    `json:"overlay,omitempty"` // 0-90, percent of black over the image
	Light   bool   `json:"light_text,omitempty"`
}

func decode(raw string, dst any, what string) error {
	d := json.NewDecoder(bytes.NewReader([]byte(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil || d.Decode(&struct{}{}) != io.EOF {
		return validate.Invalid(what + " is not valid")
	}
	return nil
}

func link(v string, image bool) bool {
	if v == "" {
		return true
	}
	if image {
		return validate.Link(v, false, "http", "https")
	}
	return validate.Link(v, true, "http", "https", "mailto", "tel")
}

// Normalize checks a JSON list of components and returns it re-encoded. "" is an empty list.
func Normalize(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "[]", nil
	}
	if len(raw) > MaxBytes {
		return "", validate.Invalid("components are too large")
	}
	var list []Block
	if err := decode(raw, &list, "components"); err != nil {
		return "", err
	}
	if len(list) > maxBlocks {
		return "", validate.Invalid("too many components (max 20)")
	}
	for _, b := range list {
		if !types[b.Type] {
			return "", validate.Invalid("unknown component type")
		}
		if len(b.ID) > 40 || len(b.Items) > maxItems {
			return "", validate.Invalid("component is too large (max 24 items)")
		}
		if len(b.Title) > 200 || len(b.Text) > 5000 || len(b.ButtonLabel) > 60 {
			return "", validate.Invalid("component text is too long")
		}
		if !link(b.ButtonURL, false) {
			return "", validate.Invalid("button link is not allowed")
		}
		for _, it := range b.Items {
			if len(it.Title) > 200 || len(it.Text) > 1000 {
				return "", validate.Invalid("item text is too long")
			}
			if !link(it.Image, true) || !link(it.URL, false) {
				return "", validate.Invalid("item image or link is not allowed")
			}
		}
	}
	if list == nil {
		list = []Block{}
	}
	out, err := json.Marshal(list)
	return string(out), err
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// NormalizeBackground checks a background and returns it re-encoded. "" stays "" (theme default).
func NormalizeBackground(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	var bg Background
	if err := decode(raw, &bg, "background"); err != nil {
		return "", err
	}
	switch bg.Type {
	case "none", "color", "gradient", "image":
	default:
		return "", validate.Invalid("unknown background type")
	}
	for _, c := range []string{bg.Color, bg.Color2} {
		if c != "" && !hexColor.MatchString(c) {
			return "", validate.Invalid("colors must look like #aabbcc")
		}
	}
	if bg.Angle < 0 || bg.Angle > 360 || bg.Overlay < 0 || bg.Overlay > 90 {
		return "", validate.Invalid("angle or overlay is out of range")
	}
	if !link(bg.Image, true) || strings.ContainsAny(bg.Image, "\"'() ") {
		return "", validate.Invalid("background image address is not allowed")
	}
	out, err := json.Marshal(bg)
	return string(out), err
}
