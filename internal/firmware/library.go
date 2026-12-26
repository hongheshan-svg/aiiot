package firmware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entfirmware "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const (
	maxLanguages = 20
	maxNotes     = 4000
	maxName      = 64
)

// File is an uploaded file held on disk until it is stored.
type File struct {
	f    *os.File
	size int64
	sum  string
}

// Close removes the file.
func (f *File) Close() {
	if f != nil && f.f != nil {
		_ = f.f.Close()
		_ = os.Remove(f.f.Name())
	}
}

// Spool copies r to a temporary file, at most MaxSize bytes of it.
func (s *Service) Spool(r io.Reader) (*File, error) {
	f, err := os.CreateTemp("", "aiiot-firmware-*")
	if err != nil {
		return nil, fmt.Errorf("firmware: spool: %w", err)
	}
	out := &File{f: f}
	sum := sha256.New()
	out.size, err = io.Copy(io.MultiWriter(f, sum), io.LimitReader(r, s.o.MaxSize+1))
	switch {
	case err != nil:
		out.Close()
		return nil, fmt.Errorf("firmware: spool: %w", err)
	case out.size > s.o.MaxSize:
		out.Close()
		return nil, ErrTooLarge
	}
	out.sum = hex.EncodeToString(sum.Sum(nil))
	return out, nil
}

// Spec is what the uploader says about a file. Chip and ProjectName are
// optional: what is said must agree with the image.
type Spec struct {
	ProductID                     uuid.UUID
	Version, Component, BoardType string
	// Kind is KindESP when empty.
	Kind, Chip, ProjectName, MinVersion string
	Notes                               map[string]string
}

func checkNotes(notes map[string]string) (map[string]string, error) {
	out := map[string]string{}
	if len(notes) > maxLanguages {
		return nil, invalid("release_notes", NotAllowed, "too many languages")
	}
	for tag, text := range notes {
		lang := core.ParseLanguage(tag)
		if lang == "" {
			return nil, invalid("release_notes", Format, "the languages are BCP 47 tags")
		}
		if !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxNotes {
			return nil, invalid("release_notes", Format, "too long")
		}
		if text != "" {
			out[lang] = text
		}
	}
	return out, nil
}

// protocolOf returns the protocol of a product and what it supports.
func (s *Service) support(ctx context.Context, productID uuid.UUID) (Support, error) {
	p, err := s.store.Client(ctx).Product.Query().Where(product.ID(productID)).Only(ctx)
	if ent.IsNotFound(err) {
		return Support{}, invalid("product_id", NotAllowed, "no such product")
	}
	if err != nil {
		return Support{}, fmt.Errorf("firmware: read the product: %w", err)
	}
	if s.o.Support != nil {
		if sup, ok := s.o.Support(p.Protocol); ok {
			return sup, nil
		}
	}
	return Support{}, ErrUnsupported
}

// Upload adds a draft to the library.
func (s *Service) Upload(ctx context.Context, spec Spec, file *File) (*ent.Firmware, error) {
	if spec.Kind == "" {
		spec.Kind = KindESP
	}
	if _, ok := parseVersion(spec.Version); !ok {
		return nil, invalid("version", Format, "dotted integers such as 2.6.1")
	}
	if _, ok := parseVersion(spec.MinVersion); !ok && spec.MinVersion != "" {
		return nil, invalid("min_version", Format, "dotted integers such as 2.6.1")
	}
	spec.Version, spec.MinVersion = canonical(spec.Version), canonical(spec.MinVersion)
	for _, v := range []struct{ field, value string }{{"component", spec.Component}, {"board_type", spec.BoardType},
		{"chip", spec.Chip}, {"project_name", spec.ProjectName}} {
		if len(v.value) > maxName || !utf8.ValidString(v.value) {
			return nil, invalid(v.field, Format, "too long")
		}
	}
	notes, err := checkNotes(spec.Notes)
	if err != nil {
		return nil, err
	}
	sup, err := s.support(ctx, spec.ProductID)
	if err != nil {
		return nil, err
	}
	if !sup.takes(spec.Kind) {
		return nil, invalid("kind", NotAllowed, "the devices of this product do not install this kind of image")
	}
	if file.size == 0 {
		return nil, invalid("file", Required, "empty")
	}
	if spec.Kind == KindESP {
		head := make([]byte, espHeaderSize)
		n, err := file.f.ReadAt(head, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("firmware: read the file: %w", err)
		}
		img, err := readImage(head[:n])
		if err != nil {
			return nil, err
		}
		switch {
		case !sameVersion(img.version, spec.Version):
			return nil, invalid("version", NotAllowed, fmt.Sprintf("the image says %q", img.version))
		case spec.Chip != "" && spec.Chip != img.chip:
			return nil, invalid("chip", NotAllowed, fmt.Sprintf("the image is for %q", img.chip))
		case spec.ProjectName != "" && spec.ProjectName != img.project:
			return nil, invalid("project_name", NotAllowed, fmt.Sprintf("the image says %q", img.project))
		}
		spec.Chip, spec.ProjectName = img.chip, img.project
		// An image for another chip or project than the ones before for the same
		// boards is a mistake that no device would survive unnoticed.
		others, err := s.store.Client(ctx).Firmware.Query().Where(entfirmware.ProductID(spec.ProductID),
			entfirmware.Component(spec.Component), entfirmware.BoardType(spec.BoardType), entfirmware.Kind(KindESP),
			entfirmware.StatusNEQ(entfirmware.StatusWithdrawn)).All(ctx)
		if err != nil {
			return nil, fmt.Errorf("firmware: read the library: %w", err)
		}
		for _, o := range others {
			switch {
			case o.Chip != img.chip:
				return nil, invalid("chip", NotAllowed, fmt.Sprintf("version %s of these boards is for %q", o.Version, o.Chip))
			case o.ProjectName != img.project:
				return nil, invalid("project_name", NotAllowed,
					fmt.Sprintf("version %s of these boards is of %q", o.Version, o.ProjectName))
			}
		}
	}
	tenantID, ok := tenancy.Tenant(ctx)
	if !ok {
		return nil, tenancy.ErrNoScope
	}
	id := store.NewID()
	key := "firmware/" + tenantID.String() + "/" + id.String()
	if _, err := file.f.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("firmware: rewind: %w", err)
	}
	if _, err := s.blob.Put(ctx, key, file.f, file.size, blob.PutOptions{}); err != nil {
		return nil, fmt.Errorf("firmware: store the file: %w", err)
	}
	row, err := s.store.Client(ctx).Firmware.Create().SetID(id).SetProductID(spec.ProductID).SetVersion(spec.Version).
		SetComponent(spec.Component).SetBoardType(spec.BoardType).SetKind(spec.Kind).SetChip(spec.Chip).
		SetProjectName(spec.ProjectName).SetMinVersion(spec.MinVersion).SetBlobKey(key).SetSize(file.size).
		SetSha256(file.sum).SetReleaseNotes(notes).Save(ctx)
	if err != nil {
		cleanup, cancel := background(ctx)
		defer cancel()
		if derr := s.blob.Delete(cleanup, key); derr != nil {
			s.o.Log.Warn("could not remove the file of a refused upload", "error", derr)
		}
		if store.IsDuplicate(err) {
			return nil, ErrExists
		}
		return nil, fmt.Errorf("firmware: add: %w", err)
	}
	return row, nil
}

// Get returns one firmware.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*ent.Firmware, error) {
	row, err := s.store.Client(ctx).Firmware.Query().Where(entfirmware.ID(id)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNotFound
	}
	return row, err
}

// SetNotes replaces the release notes, which are the only thing of a firmware
// that may change.
func (s *Service) SetNotes(ctx context.Context, id uuid.UUID, notes map[string]string) (*ent.Firmware, error) {
	clean, err := checkNotes(notes)
	if err != nil {
		return nil, err
	}
	err = s.store.Client(ctx).Firmware.UpdateOneID(id).SetReleaseNotes(clean).Exec(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("firmware: notes: %w", err)
	}
	return s.Get(ctx, id)
}

// Release makes a draft available to the owners and to campaigns.
func (s *Service) Release(ctx context.Context, id uuid.UUID) (*ent.Firmware, error) {
	n, err := s.store.Client(ctx).Firmware.Update().
		Where(entfirmware.ID(id), entfirmware.StatusEQ(entfirmware.StatusDraft)).
		SetStatus(entfirmware.StatusReleased).SetReleasedAt(s.now()).Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("firmware: release: %w", err)
	}
	row, err := s.Get(ctx, id)
	if err == nil && n == 0 && row.Status != entfirmware.StatusReleased {
		return nil, ErrState
	}
	return row, err
}

// Withdraw stops every offer and download of a released firmware, for good:
// its open records are cancelled and its campaigns ended.
func (s *Service) Withdraw(ctx context.Context, id uuid.UUID) (row *ent.Firmware, err error) {
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// First: whoever is offering it holds this row.
		n, err := c.Firmware.Update().Where(entfirmware.ID(id), entfirmware.StatusEQ(entfirmware.StatusReleased)).
			SetStatus(entfirmware.StatusWithdrawn).Save(ctx)
		if err != nil {
			return err
		}
		if row, err = s.Get(ctx, id); err != nil {
			return err
		}
		if n == 0 {
			if row.Status == entfirmware.StatusWithdrawn {
				return nil
			}
			return ErrState
		}
		if err := c.OTARecord.Update().Where(otarecord.FirmwareID(id), otarecord.Open(true)).
			SetStatus(otarecord.StatusCancelled).SetOpen(false).SetError(codeWithdrawn).SetFinishedAt(s.now()).
			Exec(ctx); err != nil {
			return err
		}
		return c.OTACampaign.Update().Where(otacampaign.FirmwareID(id), otacampaign.StatusNEQ(otacampaign.StatusDone)).
			SetStatus(otacampaign.StatusDone).SetPauseReason(codeWithdrawn).SetFinishedAt(s.now()).Exec(ctx)
	})
	if err != nil {
		return nil, fmt.Errorf("firmware: withdraw: %w", err)
	}
	return row, nil
}

// Delete removes a draft and its file.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	bin := blobtrash.Bin{Store: s.store, Blob: s.blob, Log: s.o.Log}
	var key string
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		row, err := s.Get(ctx, id)
		if err != nil {
			return err
		}
		key = row.BlobKey
		n, err := c.Firmware.Delete().Where(entfirmware.ID(id), entfirmware.StatusEQ(entfirmware.StatusDraft)).Exec(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrState
		}
		return bin.Discard(ctx, key)
	})
	if err != nil {
		return fmt.Errorf("firmware: delete: %w", err)
	}
	if s.blob != nil {
		bin.Empty(ctx, key)
	}
	return nil
}
