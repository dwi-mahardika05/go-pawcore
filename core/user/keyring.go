package core

import (
	"errors"

	"github.com/golang-jwt/jwt/v5"
)

type keyring struct {
	current  []byte
	previous [][]byte
}

func newKeyring(current []byte, previous [][]byte) *keyring {
	keys := &keyring{
		current: append([]byte(nil), current...),
	}

	for _, key := range previous {
		if len(key) > 0 {
			keys.previous = append(
				keys.previous,
				append([]byte(nil), key...),
			)
		}
	}

	return keys
}

// sign always uses the current secret.
func (k *keyring) sign(claims jwt.Claims) (string, error) {
	if len(k.current) == 0 {
		return "", errors.New("jwt: current secret is empty")
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(k.current)
}

// keyfunc verifies using the current secret or any previous one, so the secret can be rotated
// without logging everyone out. jwt tries each key of the set until one verifies the signature.
func (k *keyring) keyfunc(token *jwt.Token) (any, error) {
	if token.Method != jwt.SigningMethodHS256 {
		return nil, errors.New("jwt: unexpected signing method")
	}

	if len(k.current) == 0 {
		return nil, errors.New("jwt: current secret is empty")
	}

	keys := make([]jwt.VerificationKey, 0, 1+len(k.previous))
	keys = append(keys, k.current)
	for _, prev := range k.previous {
		keys = append(keys, prev)
	}
	return jwt.VerificationKeySet{Keys: keys}, nil
}
