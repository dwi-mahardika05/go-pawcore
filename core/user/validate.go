package core

import (
	"fmt"
	"strings"

	"github.com/dwi-mahardika05/go-pawcore/constants"
)

func invalid(msg string) error { return fmt.Errorf("%w: %s", constants.ErrInvalid, msg) }

// validPassword checks length (bcrypt only uses the first 72 bytes, so longer passwords are
// rejected instead of silently truncated) and refuses a password that is just the account's
// own email address or name.
func validPassword(p, email, name string) error {
	if len(p) < 8 || len(p) > 72 {
		return invalid("password must be 8 to 72 characters")
	}
	lp := strings.ToLower(strings.TrimSpace(p))
	if lp == strings.ToLower(strings.TrimSpace(email)) || (name != "" && lp == strings.ToLower(strings.TrimSpace(name))) {
		return invalid("password must not be your email address or name")
	}
	return nil
}
