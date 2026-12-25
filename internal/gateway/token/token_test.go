package token

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

func signer(t *testing.T, fill byte) *Signer {
	t.Helper()
	s, err := NewSigner(bytes.Repeat([]byte{fill}, 32))
	require.NoError(t, err)
	return s
}

func TestIssueVerify(t *testing.T) {
	d := core.DeviceRef{TenantID: uuid.New(), ProductID: uuid.New(), DeviceID: uuid.New(), DeviceKey: "aa:bb", ClientID: "c-1", Language: "zh-CN", Epoch: core.Epoch(0)}
	now := time.Now()
	issuer, other := signer(t, 1), signer(t, 1) // two nodes, one secret
	issuer.now = func() time.Time { return now }
	other.now = func() time.Time { return now }
	tok, err := issuer.Issue("xiaozhi", d, time.Hour)
	require.NoError(t, err)
	require.Regexp(t, regexp.MustCompile(`^[A-Za-z0-9._-]+$`), tok)
	got, err := other.Verify("xiaozhi", tok)
	require.NoError(t, err)
	require.Equal(t, d, got)

	_, err = other.Verify("mqtt-thing", tok)
	require.ErrorIs(t, err, ErrInvalid, "audience")
	_, err = signer(t, 2).Verify("xiaozhi", tok)
	require.ErrorIs(t, err, ErrInvalid, "other secret")
	for i := range tok {
		c := byte('A')
		if tok[i] == c {
			c = 'B'
		}
		_, err := other.Verify("xiaozhi", tok[:i]+string(c)+tok[i+1:])
		require.ErrorIs(t, err, ErrInvalid, "byte %d", i)
		_, err = other.Verify("xiaozhi", tok[:i])
		require.ErrorIs(t, err, ErrInvalid, "cut at %d", i)
	}
	_, err = other.Verify("xiaozhi", tok+strings.Repeat("A", maxLength))
	require.ErrorIs(t, err, ErrInvalid)

	// Generation 0 and a later one both count as presented.
	d.Epoch = core.Epoch(7)
	next, err := issuer.Issue("xiaozhi", d, time.Hour)
	require.NoError(t, err)
	got, err = other.Verify("xiaozhi", next)
	require.NoError(t, err)
	require.Equal(t, core.Epoch(7), got.Epoch)

	now = now.Add(time.Hour)
	_, err = other.Verify("xiaozhi", tok)
	require.ErrorIs(t, err, ErrExpired)
}

func TestIssueRejects(t *testing.T) {
	_, err := NewSigner(make([]byte, 31))
	require.Error(t, err)
	s := signer(t, 1)
	d := core.DeviceRef{TenantID: uuid.New(), ProductID: uuid.New(), DeviceID: uuid.New()}
	_, err = s.Issue("", d, time.Hour)
	require.Error(t, err)
	_, err = s.Issue("x", d, 0)
	require.Error(t, err)
	_, err = s.Issue("x", core.DeviceRef{}, time.Hour)
	require.Error(t, err)
	_, err = s.Issue("x", d, time.Hour) // no epoch
	require.Error(t, err)
	d.Epoch = core.Epoch(-1)
	_, err = s.Issue("x", d, time.Hour)
	require.Error(t, err)
	d.Epoch = core.Epoch(0)
	d.ClientID = strings.Repeat("x", maxLength)
	_, err = s.Issue("x", d, time.Hour)
	require.Error(t, err)
}
