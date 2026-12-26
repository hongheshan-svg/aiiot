// Package blobtrash removes objects from the object store so that none is left
// behind: what is to go is first recorded in the database, in the transaction
// that removes the rows naming it, and the record stays until the object is
// gone. Empty removes at once; Sweep, a job of the worker, retries the rest.
package blobtrash

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/blobdeletion"
)

const (
	// emptyTimeout bounds removing right away; what is left waits for Sweep.
	emptyTimeout = 30 * time.Second
	sweepBatch   = 100
)

// Bin is safe for concurrent use.
type Bin struct {
	Store *store.Store
	Blob  blob.Store
	Log   *slog.Logger
}

// Discard records objects to be removed. Call it in the transaction that
// removes what names them, and Empty once that has been committed. ctx is bound
// to the tenant.
func (b Bin) Discard(ctx context.Context, keys ...string) error {
	c := b.Store.Client(ctx)
	rows := make([]*ent.BlobDeletionCreate, 0, len(keys))
	for _, k := range keys {
		if k != "" {
			rows = append(rows, c.BlobDeletion.Create().SetBlobKey(k))
		}
	}
	// In batches: an account may have more recordings than one statement holds.
	for len(rows) > 0 {
		n := min(len(rows), sweepBatch)
		if err := c.BlobDeletion.CreateBulk(rows[:n]...).Exec(ctx); err != nil {
			return fmt.Errorf("blobtrash: record: %w", err)
		}
		rows = rows[n:]
	}
	return nil
}

// Reserve records, before an object is written, that it is to be removed at
// due unless Keep is called by then. So an upload that fails or whose node dies
// leaves no file behind. due must be well after the write has to be over.
func (b Bin) Reserve(ctx context.Context, key string, due time.Time) error {
	if err := b.Store.Client(ctx).BlobDeletion.Create().SetBlobKey(key).SetUpdatedAt(due.UTC()).Exec(ctx); err != nil {
		return fmt.Errorf("blobtrash: reserve: %w", err)
	}
	return nil
}

// Keep takes back a reservation. Call it in the transaction that names the
// object. It fails if the reservation has been acted on.
func (b Bin) Keep(ctx context.Context, key string) error {
	n, err := b.Store.Client(ctx).BlobDeletion.Delete().Where(blobdeletion.BlobKey(key)).Exec(ctx)
	if err == nil && n != 1 {
		err = errors.New("the object has been removed meanwhile")
	}
	if err != nil {
		return fmt.Errorf("blobtrash: keep: %w", err)
	}
	return nil
}

// Empty removes discarded objects now. It goes on when ctx is cancelled, so
// that a client that hangs up leaves no files behind; what cannot be removed is
// logged and left to Sweep. Do not call it inside a transaction.
func (b Bin) Empty(ctx context.Context, keys ...string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), emptyTimeout)
	defer cancel()
	for _, k := range keys {
		if k == "" {
			continue
		}
		if err := b.Blob.Delete(ctx, k); err != nil {
			b.warn("cannot delete an object, it will be retried", err)
			continue
		}
		if _, err := b.Store.Client(ctx).BlobDeletion.Delete().Where(blobdeletion.BlobKey(k)).Exec(ctx); err != nil {
			b.warn("cannot forget a deleted object", err)
		}
	}
}

func (b Bin) warn(message string, err error) {
	if b.Log != nil {
		b.Log.Warn(message, "error", err)
	}
}

// Sweep removes a batch of the discarded objects, those tried longest ago
// first, and returns how many went. ctx is bound to a tenant, or bypasses the
// binding to sweep them all.
func Sweep(ctx context.Context, s *store.Store, objects blob.Store) (int, error) {
	c := s.Client(ctx)
	// A later time is that of a reservation that is not due.
	rows, err := c.BlobDeletion.Query().Where(blobdeletion.UpdatedAtLTE(time.Now().UTC())).
		Order(blobdeletion.ByUpdatedAt(), blobdeletion.ByID()).Limit(sweepBatch).All(ctx)
	if err != nil {
		return 0, fmt.Errorf("blobtrash: sweep: %w", err)
	}
	removed := 0
	var failed error
	for _, r := range rows {
		if err := objects.Delete(ctx, r.BlobKey); err != nil {
			failed = err
			// To the back of the line, so that it does not hold up the others.
			if err := c.BlobDeletion.UpdateOne(r).SetUpdatedAt(time.Now()).Exec(ctx); err != nil && !ent.IsNotFound(err) {
				return removed, fmt.Errorf("blobtrash: sweep: %w", err)
			}
			continue
		}
		if err := c.BlobDeletion.DeleteOne(r).Exec(ctx); err != nil && !ent.IsNotFound(err) {
			return removed, fmt.Errorf("blobtrash: sweep: %w", err)
		}
		removed++
	}
	if failed != nil {
		return removed, fmt.Errorf("blobtrash: sweep: %w", failed)
	}
	return removed, nil
}
