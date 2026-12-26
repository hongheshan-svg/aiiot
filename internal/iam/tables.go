package iam

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminrefreshtoken"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pushphone"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/refreshtoken"
)

func toValidUTF8(s string) string { return strings.ToValidUTF8(s, "") }

// userTokens is the table of app users. ctx is bound to their tenant.
type userTokens struct{ store *store.Store }

func (t userTokens) find(ctx context.Context, hash string) (*refreshRow, error) {
	r, err := t.store.Client(ctx).RefreshToken.Query().Where(refreshtoken.TokenHash(hash)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &refreshRow{id: r.ID, family: r.FamilyID, owner: r.UserID, expires: r.ExpiresAt, used: r.UsedAt, revoked: r.RevokedAt}, nil
}

func (t userTokens) hold(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	n, err := t.store.Client(ctx).RefreshToken.Update().
		Where(refreshtoken.ID(id), refreshtoken.RevokedAtIsNil()).SetUpdatedAt(now).Save(ctx)
	return n == 1, err
}

func (t userTokens) markUsed(ctx context.Context, id uuid.UUID, now time.Time) error {
	return t.store.Client(ctx).RefreshToken.Update().
		Where(refreshtoken.ID(id), refreshtoken.UsedAtIsNil()).SetUsedAt(now).Exec(ctx)
}

func (t userTokens) insert(ctx context.Context, hash string, family, owner uuid.UUID, expires time.Time, c Client) error {
	return t.store.Client(ctx).RefreshToken.Create().SetTokenHash(hash).SetFamilyID(family).SetUserID(owner).
		SetExpiresAt(expires).SetIP(c.IP()).SetUserAgent(clip(c.UserAgent, maxUserAgent)).Exec(ctx)
}

// revoke also forgets the phones that the sign-in registered for pushes.
func (t userTokens) revoke(ctx context.Context, family uuid.UUID, now time.Time) (int, error) {
	if _, err := t.store.Client(ctx).PushPhone.Delete().Where(pushphone.SessionID(family)).Exec(ctx); err != nil {
		return 0, err
	}
	return t.revokeRows(ctx, family, now)
}

func (t userTokens) revokeRows(ctx context.Context, family uuid.UUID, now time.Time) (int, error) {
	return t.store.Client(ctx).RefreshToken.Update().
		Where(refreshtoken.FamilyID(family), refreshtoken.RevokedAtIsNil()).SetRevokedAt(now).Save(ctx)
}

// adminTokens is the table of console accounts. ctx has the admin-auth bypass.
type adminTokens struct {
	store  *store.Store
	tenant *uuid.UUID // of the account that inserts
}

func (t adminTokens) find(ctx context.Context, hash string) (*refreshRow, error) {
	r, err := t.store.Client(ctx).AdminRefreshToken.Query().Where(adminrefreshtoken.TokenHash(hash)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &refreshRow{id: r.ID, family: r.FamilyID, owner: r.AdminUserID, expires: r.ExpiresAt, used: r.UsedAt, revoked: r.RevokedAt}, nil
}

func (t adminTokens) hold(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	n, err := t.store.Client(ctx).AdminRefreshToken.Update().
		Where(adminrefreshtoken.ID(id), adminrefreshtoken.RevokedAtIsNil()).SetUpdatedAt(now).Save(ctx)
	return n == 1, err
}

func (t adminTokens) markUsed(ctx context.Context, id uuid.UUID, now time.Time) error {
	return t.store.Client(ctx).AdminRefreshToken.Update().
		Where(adminrefreshtoken.ID(id), adminrefreshtoken.UsedAtIsNil()).SetUsedAt(now).Exec(ctx)
}

func (t adminTokens) insert(ctx context.Context, hash string, family, owner uuid.UUID, expires time.Time, c Client) error {
	return t.store.Client(ctx).AdminRefreshToken.Create().SetTokenHash(hash).SetFamilyID(family).SetAdminUserID(owner).
		SetNillableTenantID(t.tenant).SetExpiresAt(expires).SetIP(c.IP()).SetUserAgent(clip(c.UserAgent, maxUserAgent)).Exec(ctx)
}

func (t adminTokens) revoke(ctx context.Context, family uuid.UUID, now time.Time) (int, error) {
	return t.store.Client(ctx).AdminRefreshToken.Update().
		Where(adminrefreshtoken.FamilyID(family), adminrefreshtoken.RevokedAtIsNil()).SetRevokedAt(now).Save(ctx)
}
