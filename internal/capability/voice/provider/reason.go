package provider

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Classify says why a call to a service failed, and returns what the service
// said about it, if anything. The message is not cleaned; see service.Clean.
func Classify(err error) (service.Reason, string) {
	var f *service.Failure
	if errors.As(err, &f) {
		return f.Reason, f.Message
	}
	var e *Error
	var message string
	if errors.As(err, &e) {
		message = strings.TrimSpace(e.Code + " " + e.Message)
	}
	switch {
	case egress.Refused(err):
		return service.WrongAddress, ""
	case errors.Is(err, context.DeadlineExceeded):
		return service.Timeout, message
	case service.Misaddressed(err):
		return service.WrongAddress, ""
	case e == nil:
		return service.Unknown, ""
	}
	said := strings.ToLower(message)
	mentions := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(said, w) {
				return true
			}
		}
		return false
	}
	switch e.Kind {
	case KindAuth:
		if e.Status == http.StatusForbidden || mentions("permission", "not granted", "access denied", "accessdenied") {
			return service.NoPermission, message
		}
		return service.WrongKey, message
	case KindRateLimited:
		return service.Quota, message
	case KindTimeout:
		return service.Timeout, message
	case KindOverloaded:
		return service.Unavailable, message
	case KindUnsupportedLanguage:
		return service.Unsupported, message
	case KindBadResponse:
		return service.BadResponse, message
	case KindInvalidRequest:
		// Vendors answer about a model or resource the account may not use
		// with "not found" or "invalid".
		if mentions("model", "endpoint", "resource") && mentions("not found", "notfound", "not exist", "does not exist", "not_found", "permission", "not granted", "access", "not open") {
			return service.NoPermission, message
		}
		if e.Status == http.StatusNotFound {
			return service.WrongAddress, message
		}
		return service.Invalid, message
	}
	if e.Status >= 500 {
		return service.Unavailable, message
	}
	return service.Network, message
}
