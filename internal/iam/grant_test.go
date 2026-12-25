package iam_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
)

func TestGrantedPermissions(t *testing.T) {
	for _, r := range []iam.Role{iam.PlatformAdmin, iam.TenantAdmin, iam.Operator, iam.Viewer} {
		require.False(t, iam.Allows(r, iam.ConversationRead), r)
		require.False(t, iam.AccountAllows(&ent.AdminUser{Role: r}, iam.ConversationRead), r)
		a := &ent.AdminUser{Role: r, Grants: []string{string(iam.ConversationRead), string(iam.TenantManage)}}
		require.True(t, iam.AccountAllows(a, iam.ConversationRead), r)
		require.Contains(t, iam.Effective(a), iam.ConversationRead)
		// Only what can be granted counts as a grant.
		require.Equal(t, iam.Allows(r, iam.TenantManage), iam.AccountAllows(a, iam.TenantManage), r)
	}
	require.True(t, iam.Known(iam.ConversationRead))
	require.True(t, iam.Grantable(iam.ConversationRead))
	// The schema accepts the same codes.
	require.NoError(t, adminuser.GrantsValidator([]string{string(iam.ConversationRead)}))
	require.Error(t, adminuser.GrantsValidator([]string{string(iam.TenantManage)}))
}
