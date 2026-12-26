package service

import (
	"encoding/base64"
	"net/url"
	"strings"
)

// spellings are the forms a secret may come back in.
func spellings(secret string) []string {
	if strings.TrimSpace(secret) == "" {
		return nil
	}
	return []string{secret, url.QueryEscape(secret), url.PathEscape(secret), strings.ToLower(secret),
		strings.ToUpper(secret), base64.StdEncoding.EncodeToString([]byte(secret)),
		base64.RawURLEncoding.EncodeToString([]byte(secret))}
}
