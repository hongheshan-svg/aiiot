package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Timeout bounds one call of a vendor.
const Timeout = 15 * time.Second

const maxReply = 16 << 10

// Do performs a request of a driver and reads the reply. A failure to get one
// is returned as a Result; the error itself is not kept, because it may spell
// the address, and with it a token.
func Do(client *http.Client, req *http.Request) (status int, header http.Header, body []byte, failed *Result) {
	res, err := client.Do(req)
	if err == nil {
		defer func() { _ = res.Body.Close() }()
		body, err = io.ReadAll(io.LimitReader(res.Body, maxReply))
		if err == nil {
			return res.StatusCode, res.Header, body, nil
		}
	}
	switch {
	case egress.Refused(err):
		return 0, nil, nil, &Result{Status: Permanent, Reason: service.WrongAddress, Detail: "address_refused"}
	case errors.Is(err, context.DeadlineExceeded):
		return 0, nil, nil, &Result{Status: Retry, Reason: service.Timeout}
	}
	return 0, nil, nil, &Result{Status: Retry, Reason: service.Network}
}

// RetryAfter reads the header of that name, in seconds or as a date.
func RetryAfter(h http.Header) time.Duration {
	v := h.Get("Retry-After")
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(time.Until(t), 0)
	}
	return 0
}

// Settings decodes the settings of a driver, refusing unknown ones.
func Settings(raw []byte, into any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return errors.New("push: the settings have an unknown field or a wrong type")
	}
	return nil
}
