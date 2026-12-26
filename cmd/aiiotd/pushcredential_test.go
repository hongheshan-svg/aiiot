package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	_ "github.com/hongheshan-svg/aiiot/internal/infra/push/fake"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

// The development sender wants a data directory when it is opened, which only
// to check a set-up needs none of.
func TestTheDevelopmentPushCanBeSetUp(t *testing.T) {
	sealer, err := crypto.NewSealer(make([]byte, 32))
	require.NoError(t, err)
	s := storetest.New(t)
	_, err = credentialSpec{kind: "push", provider: "fake", name: "demo"}.set(storetest.Tenant(t, s), s, sealer)
	require.NoError(t, err)
}
