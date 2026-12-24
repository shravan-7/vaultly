package service

import (
	"encoding/base32"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// oneTimeKeyMinBytes refuses what is plainly not a key: a code typed in its
// place, say.
const oneTimeKeyMinBytes = 5

// ErrInvalidOneTimeKey: neither a base32 key nor an otpauth://totp/ address.
var ErrInvalidOneTimeKey = errors.New("not a one-time code key")

// NormalizeOneTimeKey checks the key an authenticator app is set up with
// (RFC 6238): the base32 text a site shows, or the otpauth://totp/ address in
// its QR code. A key comes back in capitals without spaces, an address as it
// was, and "" as "".
func NormalizeOneTimeKey(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, "://") {
		return cleanOneTimeKey(raw)
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "otpauth") || !strings.EqualFold(u.Host, "totp") {
		return "", ErrInvalidOneTimeKey
	}
	q := u.Query()
	if _, err := cleanOneTimeKey(q.Get("secret")); err != nil {
		return "", err
	}
	if !slices.Contains([]string{"", "SHA1", "SHA256", "SHA512"}, strings.ToUpper(q.Get("algorithm"))) ||
		!inRange(q.Get("digits"), 6, 8) || !inRange(q.Get("period"), 1, 300) {
		return "", ErrInvalidOneTimeKey
	}
	return raw, nil
}

func cleanOneTimeKey(raw string) (string, error) {
	key := strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "=", "").Replace(raw))
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(key)
	if err != nil || len(b) < oneTimeKeyMinBytes {
		return "", ErrInvalidOneTimeKey
	}
	return key, nil
}

// inRange reports whether v is absent or a number from lo to hi.
func inRange(v string, lo, hi int) bool {
	if v == "" {
		return true
	}
	n, err := strconv.Atoi(v)
	return err == nil && n >= lo && n <= hi
}
