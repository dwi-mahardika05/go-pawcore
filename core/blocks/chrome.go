package blocks

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/core/validate"
)

// Chrome is the look of the landing header or footer. Empty fields keep the theme.
type Chrome struct {
	Type    string `json:"type"` // theme | color | gradient
	Color   string `json:"color,omitempty"`
	Color2  string `json:"color2,omitempty"`
	Angle   int    `json:"angle,omitempty"`
	Opacity int    `json:"opacity"` // 0-100 percent; 0 is fully transparent, so never omitted
	Text    string `json:"text,omitempty"`
	Active  string `json:"active,omitempty"` // underline of the current menu item
	Font    string `json:"font,omitempty"`   // Google Fonts family
	Overlay bool   `json:"overlay,omitempty"`
}

var fontName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ]{0,59}$`)

// NormalizeChrome checks a header or footer look and returns it re-encoded. "" stays "".
func NormalizeChrome(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	var c Chrome
	if err := decode(raw, &c, "header/footer style"); err != nil {
		return "", err
	}
	if c.Type != "theme" && c.Type != "color" && c.Type != "gradient" {
		return "", validate.Invalid("unknown header/footer background type")
	}
	for _, v := range []string{c.Color, c.Color2, c.Text, c.Active} {
		if v != "" && !hexColor.MatchString(v) {
			return "", validate.Invalid("colors must look like #aabbcc")
		}
	}
	if c.Angle < 0 || c.Angle > 360 || c.Opacity < 0 || c.Opacity > 100 {
		return "", validate.Invalid("angle or opacity is out of range")
	}
	if c.Font != "" && !fontName.MatchString(c.Font) {
		return "", validate.Invalid("font must be a Google Fonts name")
	}
	out, err := json.Marshal(c)
	return string(out), err
}
