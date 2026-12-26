package push

import (
	"encoding/base64"
	"encoding/json"
)

// JWT builds a compact JSON web token of header and claims, signed by sign over
// the two encoded parts.
func JWT(header, claims any, sign func(data []byte) ([]byte, error)) (string, error) {
	enc := base64.RawURLEncoding
	h, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	c, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	data := enc.EncodeToString(h) + "." + enc.EncodeToString(c)
	sum, err := sign([]byte(data))
	if err != nil {
		return "", err
	}
	return data + "." + enc.EncodeToString(sum), nil
}
