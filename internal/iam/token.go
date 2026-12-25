package iam

import (
	"crypto/hmac"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

// An access token is prefix + base64(claims) + "." + base64(HMAC). Each
// audience has its own prefix and its own key, derived from the shared secret,
// and device tokens use a third one: no kind is accepted as another.
const (
	appPrefix   = "ua1."
	adminPrefix = "aa1."
	maxToken    = 1024
)

// Claims say who an access token speaks for. They are not enough to act on: the
// account is loaded on every request.
type Claims struct {
	Account uuid.UUID `json:"sub"`
	// Tenant is uuid.Nil for a platform administrator.
	Tenant uuid.UUID `json:"tid"`
	// Session is the family of refresh tokens of the sign-in.
	Session uuid.UUID `json:"sid"`
	Expires int64     `json:"exp"`
}

func (s *Service) sign(prefix string, key []byte, c Claims) string {
	c.Expires = s.now().Add(AccessTTL).Unix()
	b, err := json.Marshal(c)
	if err != nil {
		panic("iam: " + err.Error()) // only fixed types
	}
	body := prefix + base64.RawURLEncoding.EncodeToString(b)
	return body + "." + base64.RawURLEncoding.EncodeToString(mac(key, body))
}

func (s *Service) open(prefix string, key []byte, token string) (Claims, error) {
	var c Claims
	dot := strings.LastIndexByte(token, '.')
	if len(token) > maxToken || !strings.HasPrefix(token, prefix) || dot < len(prefix) {
		return c, ErrTokenInvalid
	}
	body := token[:dot]
	// Strict: a token has exactly one valid spelling.
	enc := base64.RawURLEncoding.Strict()
	sum, err := enc.DecodeString(token[dot+1:])
	if err != nil || !hmac.Equal(sum, mac(key, body)) {
		return c, ErrTokenInvalid
	}
	raw, err := enc.DecodeString(body[len(prefix):])
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Account == uuid.Nil {
		return Claims{}, ErrTokenInvalid
	}
	if !s.now().Before(time.Unix(c.Expires, 0)) {
		return Claims{}, ErrTokenExpired
	}
	return c, nil
}

// VerifyAppToken checks an access token of an app user.
func (s *Service) VerifyAppToken(token string) (Claims, error) {
	c, err := s.open(appPrefix, s.appKey, token)
	if err == nil && c.Tenant == uuid.Nil {
		return Claims{}, ErrTokenInvalid
	}
	return c, err
}
