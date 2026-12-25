// Package rest is what both audiences of the API share: problem documents,
// request decoding, paging, idempotency, the client address and the router.
package rest

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
)

// Error is a refusal the client is told about: a status and a stable code.
// Its text comes from the catalogue, never from here.
type Error struct {
	Status     int
	Code       string
	Fields     []FieldError
	RetryAfter time.Duration
	// Detail is appended to the problem's detail: a code from outside, such as
	// the one a device refused with, never a sentence.
	Detail string
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s", e.Status, e.Code) }

// FieldError is one refused field, as the contracts define it.
type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
	// Detail is technical text from whatever checked the value, such as a
	// protocol adapter. It is in English and is not translated.
	Detail string `json:"detail,omitempty"`
}

// E returns a refusal. Handlers return it, or one of the errors below, as their
// error.
func E(status int, code string) *Error { return &Error{Status: status, Code: code} }

// The codes that any operation can meet.
func Malformed() *Error { return E(http.StatusBadRequest, "request.malformed") }

// Refused is request.validation_failed for the given fields.
func Refused(fields ...FieldError) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "request.validation_failed", Fields: fields}
}

// Field is Refused for one field.
func Field(field, code string) *Error { return Refused(FieldError{Field: field, Code: code}) }

// Visible turns "no row in this tenant, or not the caller's" into the 404 of
// code, such as device.not_found: what a caller may not see does not exist.
// Query with the ownership condition and pass the error of the query. Other
// errors are returned unchanged.
func Visible(err error, code string) error {
	if ent.IsNotFound(err) {
		return E(http.StatusNotFound, code)
	}
	return err
}

// mapped is the one table from the errors of iam to what the client is told.
var mapped = []struct {
	err    error
	status int
	code   string
}{
	{iam.ErrUnknownAppKey, http.StatusForbidden, "app.unknown_key"},
	{iam.ErrAppSuspended, http.StatusForbidden, "app.suspended"},
	{iam.ErrTenantSuspended, http.StatusForbidden, "tenant.suspended"},
	{iam.ErrTenantMismatch, http.StatusForbidden, "app.tenant_mismatch"},
	{iam.ErrFeatureDisabled, http.StatusForbidden, "app.feature_disabled"},
	{iam.ErrAccountDisabled, http.StatusForbidden, "auth.account_disabled"},
	{iam.ErrTokenInvalid, http.StatusUnauthorized, "auth.token_invalid"},
	{iam.ErrTokenExpired, http.StatusUnauthorized, "auth.token_expired"},
	{iam.ErrRefreshInvalid, http.StatusUnauthorized, "auth.refresh_token_invalid"},
	{iam.ErrInvalidCredentials, http.StatusUnprocessableEntity, "auth.invalid_credentials"},
	{iam.ErrTooManyAttempts, http.StatusTooManyRequests, "auth.too_many_attempts"},
	{iam.ErrInvalidCode, http.StatusUnprocessableEntity, "auth.invalid_code"},
	{iam.ErrCodeExpired, http.StatusGone, "auth.code_expired"},
	{iam.ErrSendFailed, http.StatusBadGateway, "auth.sms_send_failed"},
	{iam.ErrEmailTaken, http.StatusConflict, "auth.email_taken"},
	{iam.ErrUsernameTaken, http.StatusConflict, "account.username_taken"},
	{iam.ErrAccountEmailTaken, http.StatusConflict, "account.email_taken"},
	{iam.ErrAccountNotFound, http.StatusNotFound, "account.not_found"},
	{iam.ErrTenantNotFound, http.StatusNotFound, "tenant.not_found"},
	{iam.ErrTenantExists, http.StatusConflict, "tenant.already_exists"},
	{iam.ErrRoleNotAllowed, http.StatusForbidden, "account.role_not_allowed"},
	{iam.ErrSelfChange, http.StatusConflict, "account.self_change_not_allowed"},
	{iam.ErrLastPlatformAdmin, http.StatusConflict, "account.last_platform_admin"},
}

// translate returns the refusal an error stands for, or nil for one that is the
// server's own failure.
func translate(err error) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	if e, ok := errors.AsType[*iam.Invalid](err); ok {
		// errors.Join of several refused fields.
		var fields []FieldError
		walk(err, func(i *iam.Invalid) { fields = append(fields, FieldError{Field: i.Field, Code: i.Reason}) })
		if len(fields) == 0 {
			fields = []FieldError{{Field: e.Field, Code: e.Reason}}
		}
		return Refused(fields...)
	}
	if e, ok := errors.AsType[*iam.RateLimited](err); ok {
		return &Error{Status: http.StatusTooManyRequests, Code: "request.rate_limited", RetryAfter: e.RetryAfter}
	}
	for _, m := range mapped {
		if errors.Is(err, m.err) {
			out := E(m.status, m.code)
			if t, ok := errors.AsType[*iam.TooMany](err); ok {
				out.RetryAfter = t.RetryAfter
			}
			return out
		}
	}
	return nil
}

func walk(err error, found func(*iam.Invalid)) {
	switch e := err.(type) {
	case *iam.Invalid:
		found(e)
	case interface{ Unwrap() []error }:
		for _, inner := range e.Unwrap() {
			walk(inner, found)
		}
	case interface{ Unwrap() error }:
		walk(e.Unwrap(), found)
	}
}
