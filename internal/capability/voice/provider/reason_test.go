package provider

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

func TestClassify(t *testing.T) {
	e := func(kind ErrorKind, status int, message string, cause error) error {
		return &Error{Kind: kind, Status: status, Message: message, Err: cause}
	}
	for i, c := range []struct {
		err  error
		want service.Reason
	}{
		{e(KindAuth, 401, "invalid api key", nil), service.WrongKey},
		{e(KindAuth, 403, "forbidden", nil), service.NoPermission},
		{e(KindAuth, 0, "resource not granted", nil), service.NoPermission},
		{e(KindInvalidRequest, 404, "The model or endpoint x does not exist", nil), service.NoPermission},
		{e(KindInvalidRequest, 404, "404 page not found", nil), service.WrongAddress},
		{e(KindInvalidRequest, 400, "bad field", nil), service.Invalid},
		{e(KindRateLimited, 429, "quota exceeded", nil), service.Quota},
		{e(KindOverloaded, 503, "", nil), service.Unavailable},
		{e(KindUnavailable, 500, "", nil), service.Unavailable},
		{e(KindUnavailable, 0, "connect failed", &net.OpError{Op: "dial", Err: errors.New("refused")}), service.Network},
		{e(KindUnavailable, 0, "", &net.DNSError{Name: "x", IsNotFound: true}), service.WrongAddress},
		{e(KindInvalidRequest, 0, "", egress.ErrRedirect), service.WrongAddress},
		{e(KindTimeout, 0, "", context.DeadlineExceeded), service.Timeout},
		{&service.Failure{Reason: service.Quota}, service.Quota},
		{errors.New("anything"), service.Unknown},
	} {
		got, _ := Classify(c.err)
		require.Equal(t, c.want, got, "%d: %v", i, c.err)
	}
}
