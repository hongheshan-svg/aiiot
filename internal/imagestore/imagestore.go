// Package imagestore keeps the images that app users upload, such as avatars.
//
// An upload is re-encoded, which removes its metadata, and scaled down. What
// refers to an image stores a reference ("upload:" and the object key), never a
// signed address, which expires: URL turns a reference into a fresh address.
//
// Every method needs a context bound to the tenant.
package imagestore

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/enduser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/familymember"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/imageupload"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	refPrefix = "upload:"
	// urlTTL is how long an address that URL gives works.
	urlTTL = 24 * time.Hour
	// unreferencedFor is how long an image may wait to be referred to.
	unreferencedFor = 24 * time.Hour
)

// Store is safe for concurrent use.
type Store struct {
	store *store.Store
	blob  blob.Store
	log   *slog.Logger
	trash blobtrash.Bin
	now   func() time.Time
	// decoding bounds how many images are decoded at once, since each takes
	// up to a few hundred megabytes.
	decoding chan struct{}
}

// New returns a Store. log and now may be nil.
func New(s *store.Store, b blob.Store, log *slog.Logger, now func() time.Time) *Store {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if now == nil {
		now = time.Now
	}
	return &Store{store: s, blob: b, log: log, trash: blobtrash.Bin{Store: s, Blob: b, Log: log}, now: now,
		decoding: make(chan struct{}, 2)}
}

// Save processes and stores an image of a user and returns its address. The
// errors are ErrUnsupported, ErrTooLarge or those of the infrastructure. It
// also removes older images of the user that nothing refers to.
func (s *Store) Save(ctx context.Context, userID uuid.UUID, data []byte) (string, error) {
	tenant, ok := tenancy.Tenant(ctx)
	if !ok {
		return "", tenancy.ErrNoScope
	}
	select {
	case s.decoding <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	out, ext, contentType, err := process(data)
	<-s.decoding
	if err != nil {
		return "", err
	}
	s.sweep(ctx, userID)

	id := store.NewID()
	key := "images/" + tenant.String() + "/" + userID.String() + "/" + id.String() + ext
	// The row comes first, so that no object is ever without one.
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// The account may have been deleted while the image waited.
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		return c.ImageUpload.Create().SetID(id).SetUserID(userID).SetBlobKey(key).
			SetCreatedAt(s.now().UTC().Truncate(time.Microsecond)).Exec(ctx)
	})
	if err != nil {
		return "", fmt.Errorf("imagestore: record the upload: %w", err)
	}
	if _, err := s.blob.Put(ctx, key, bytes.NewReader(out), int64(len(out)), blob.PutOptions{ContentType: contentType}); err != nil {
		if derr := s.store.Client(ctx).ImageUpload.DeleteOneID(id).Exec(ctx); derr != nil {
			s.log.Warn("cannot remove the record of a failed upload", "error", derr)
		}
		return "", fmt.Errorf("imagestore: store the image: %w", err)
	}
	if err := s.stillWanted(ctx, userID, id, key); err != nil {
		return "", err
	}
	return s.URL(ctx, refPrefix+key)
}

// stillWanted removes an object that has been stored for an account that was
// deleted meanwhile: the deletion may have looked for it before it was there.
func (s *Store) stillWanted(ctx context.Context, userID, id uuid.UUID, key string) error {
	ctx = context.WithoutCancel(ctx)
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if err := iam.LockUser(ctx, c, userID); err != nil {
			return err
		}
		_, err := c.ImageUpload.Query().Where(imageupload.ID(id)).Only(ctx)
		return err
	})
	if err == nil {
		return nil
	}
	if derr := s.trash.Discard(ctx, key); derr != nil {
		return errors.Join(err, derr)
	}
	s.trash.Empty(ctx, key)
	return fmt.Errorf("imagestore: the upload is not wanted any more: %w", err)
}

// URL is the address of a stored avatar_url: a fresh signed one for a reference
// to an upload, and anything else, such as an address an operator has entered,
// as it is.
//
// A signed address names the upload in its fragment, which is not sent to the
// server and so leaves the signature alone: what the client gives back is
// recognised whatever the object store puts into its addresses.
func (s *Store) URL(ctx context.Context, stored string) (string, error) {
	key, ok := strings.CutPrefix(stored, refPrefix)
	if !ok {
		return stored, nil
	}
	u, err := s.blob.SignedURL(ctx, key, urlTTL)
	if err != nil {
		return "", fmt.Errorf("imagestore: sign: %w", err)
	}
	return u + "#" + strings.TrimSuffix(path.Base(key), path.Ext(key)), nil
}

// Reference turns an address that Save or URL gave the user into what is stored
// in an avatar_url field. "" stays "". Any other address is refused for field.
func (s *Store) Reference(ctx context.Context, userID uuid.UUID, field, address string) (string, error) {
	if address == "" {
		return "", nil
	}
	refused := &iam.Invalid{Field: field, Reason: iam.NotAllowed}
	_, fragment, _ := strings.Cut(address, "#")
	id, err := uuid.Parse(fragment)
	if err != nil {
		return "", refused
	}
	row, err := s.store.Client(ctx).ImageUpload.Query().
		Where(imageupload.ID(id), imageupload.UserID(userID)).Only(ctx)
	if ent.IsNotFound(err) {
		return "", refused
	}
	if err != nil {
		return "", fmt.Errorf("imagestore: find the upload: %w", err)
	}
	return refPrefix + row.BlobKey, nil
}

// sweep removes the user's images that are old enough and unreferenced. It is
// best effort: what is left is tried again with the next upload.
func (s *Store) sweep(ctx context.Context, userID uuid.UUID) {
	if err := s.removeUnreferenced(ctx, userID); err != nil {
		s.log.Warn("cannot remove unreferenced images", "error", err)
	}
}

func (s *Store) removeUnreferenced(ctx context.Context, userID uuid.UUID) error {
	c := s.store.Client(ctx)
	old, err := c.ImageUpload.Query().Where(imageupload.UserID(userID),
		imageupload.CreatedAtLT(s.now().Add(-unreferencedFor))).All(ctx)
	if err != nil || len(old) == 0 {
		return err
	}
	used := map[string]bool{}
	add := func(list []string, err error) error {
		for _, ref := range list {
			used[strings.TrimPrefix(ref, refPrefix)] = true
		}
		return err
	}
	if err := errors.Join(
		add(c.EndUser.Query().Where(enduser.ID(userID)).Select(enduser.FieldAvatarURL).Strings(ctx)),
		add(c.Agent.Query().Where(agent.OwnerUserID(userID), agent.AvatarURLNEQ("")).Select(agent.FieldAvatarURL).Strings(ctx)),
		add(c.FamilyMember.Query().Where(familymember.OwnerUserID(userID), familymember.AvatarURLNEQ("")).Select(familymember.FieldAvatarURL).Strings(ctx)),
	); err != nil {
		return err
	}
	for _, row := range old {
		if used[row.BlobKey] {
			continue
		}
		if err := s.blob.Delete(ctx, row.BlobKey); err != nil {
			return err
		}
		if err := c.ImageUpload.DeleteOne(row).Exec(ctx); err != nil && !ent.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// Forget deletes the records of every image of a user, inside the caller's
// transaction, and returns the object keys, which it has discarded: empty the
// trash of them once the transaction has been committed.
func (s *Store) Forget(ctx context.Context, userID uuid.UUID) ([]string, error) {
	c := s.store.Client(ctx)
	rows, err := c.ImageUpload.Query().Where(imageupload.UserID(userID)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("imagestore: list the uploads: %w", err)
	}
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.BlobKey
	}
	if err := s.trash.Discard(ctx, keys...); err != nil {
		return nil, err
	}
	if _, err := c.ImageUpload.Delete().Where(imageupload.UserID(userID)).Exec(ctx); err != nil {
		return nil, fmt.Errorf("imagestore: forget the uploads: %w", err)
	}
	return keys, nil
}
