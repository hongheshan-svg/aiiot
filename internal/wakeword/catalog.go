package wakeword

// The words of products, the versions of their models and what a product uses.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/blob"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/pendingcommand"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceproductsetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakemodel"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakeword"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// voiceCapability is the name of the capability that wake words belong to.
const voiceCapability = "voice"

// voiceProduct checks that the product exists and holds conversations.
func voiceProduct(ctx context.Context, c *ent.Client, id uuid.UUID) error {
	p, err := c.Product.Query().Where(product.ID(id)).Only(ctx)
	switch {
	case ent.IsNotFound(err):
		return ErrNoProduct
	case err != nil:
		return err
	case !slices.Contains(p.Capabilities, voiceCapability):
		return ErrNoVoice
	}
	return nil
}

// Word is a wake word with the versions of its model, newest first.
type Word struct {
	*ent.WakeWord
	Models []*ent.WakeModel
}

// Words lists the wake words of a product, oldest first.
func (s *Service) Words(ctx context.Context, productID uuid.UUID) ([]Word, error) {
	c := s.store.Client(ctx)
	if err := voiceProduct(ctx, c, productID); err != nil {
		return nil, err
	}
	words, err := c.WakeWord.Query().Where(wakeword.ProductID(productID)).Order(wakeword.ByID()).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("wakeword: list words: %w", err)
	}
	ids := make([]uuid.UUID, len(words))
	for i, w := range words {
		ids[i] = w.ID
	}
	models, err := c.WakeModel.Query().Where(wakemodel.WakeWordIDIn(ids...)).Order(ent.Desc(wakemodel.FieldID)).All(ctx)
	if err != nil {
		return nil, fmt.Errorf("wakeword: list models: %w", err)
	}
	out := make([]Word, len(words))
	for i, w := range words {
		out[i] = Word{WakeWord: w}
		for _, m := range models {
			if m.WakeWordID == w.ID {
				out[i].Models = append(out[i].Models, m)
			}
		}
	}
	return out, nil
}

// AddWord records a wake word of a product. language is a canonical BCP 47 tag.
func (s *Service) AddWord(ctx context.Context, productID uuid.UUID, text, language string) (*ent.WakeWord, error) {
	c := s.store.Client(ctx)
	if err := voiceProduct(ctx, c, productID); err != nil {
		return nil, err
	}
	w, err := c.WakeWord.Create().SetProductID(productID).SetText(text).SetLanguage(language).Save(ctx)
	if store.IsDuplicate(err) {
		return nil, ErrWordExists
	}
	return w, err
}

// SetWordStatus retires a word or takes it up again.
func (s *Service) SetWordStatus(ctx context.Context, wordID uuid.UUID, status wakeword.Status) (*ent.WakeWord, error) {
	w, err := s.store.Client(ctx).WakeWord.UpdateOneID(wordID).SetStatus(status).Save(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNoWord
	}
	return w, err
}

// NewModel describes a version to be.
type NewModel struct {
	Version, Engine, Chip, Notes string
}

// AddModel records a draft version of the model of a word, without its file.
func (s *Service) AddModel(ctx context.Context, wordID uuid.UUID, in NewModel) (*ent.WakeModel, error) {
	c := s.store.Client(ctx)
	ok, err := c.WakeWord.Query().Where(wakeword.ID(wordID)).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNoWord
	}
	m, err := c.WakeModel.Create().SetWakeWordID(wordID).SetVersion(in.Version).SetEngine(in.Engine).
		SetChip(in.Chip).SetNotes(in.Notes).Save(ctx)
	if store.IsDuplicate(err) {
		return nil, ErrModelExists
	}
	return m, err
}

// Model returns one version.
func (s *Service) Model(ctx context.Context, id uuid.UUID) (*ent.WakeModel, error) {
	m, err := s.store.Client(ctx).WakeModel.Query().Where(wakemodel.ID(id)).Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNoModel
	}
	return m, err
}

// Upload stores the file of a draft, replacing one uploaded before. Do not call
// it inside a transaction. then runs in the transaction that records the file.
func (s *Service) Upload(ctx context.Context, id uuid.UUID, data []byte, then func(context.Context) error) (*ent.WakeModel, error) {
	m, err := s.Model(ctx, id)
	if err != nil {
		return nil, err
	}
	if m.State != wakemodel.StateDraft {
		return nil, ErrState
	}
	scope, err := tenancy.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	tenant, _ := scope.Tenant()
	key := "wake-models/" + tenant.String() + "/" + id.String() + "/" + store.NewID().String()
	if err := s.trash.Reserve(ctx, key, now().Add(reserveFor)); err != nil {
		return nil, err
	}
	put, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()
	if _, err := s.blob.Put(put, key, bytes.NewReader(data), int64(len(data)), blob.PutOptions{}); err != nil {
		s.abandon(ctx, key)
		return nil, fmt.Errorf("wakeword: store the model: %w", err)
	}
	sum := sha256.Sum256(data)
	var out *ent.WakeModel
	old := ""
	err = s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		// Writing first locks the row against a release, or another upload.
		n, err := c.WakeModel.Update().Where(wakemodel.ID(id), wakemodel.StateEQ(wakemodel.StateDraft)).
			SetUpdatedAt(now()).Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrState
		}
		if out, err = c.WakeModel.Get(ctx, id); err != nil {
			return err
		}
		old = out.BlobKey
		if out, err = c.WakeModel.UpdateOne(out).SetBlobKey(key).SetSize(int64(len(data))).
			SetSha256(hex.EncodeToString(sum[:])).Save(ctx); err != nil {
			return err
		}
		if err := s.trash.Discard(ctx, old); err != nil {
			return err
		}
		if err := s.trash.Keep(ctx, key); err != nil {
			return err
		}
		return then(ctx)
	})
	if err != nil {
		s.empty(ctx, key)
		return nil, err
	}
	s.empty(ctx, old)
	return out, nil
}

// ChangeModel releases or withdraws a version, or changes its notes; nil keeps
// what there is. A draft is released or withdrawn, a released one withdrawn. A
// version that a product uses cannot be withdrawn. Withdrawing cancels what is
// queued to send it and removes its file, so that no link to it works.
func (s *Service) ChangeModel(ctx context.Context, id uuid.UUID, state *wakemodel.State, notes *string) (*ent.WakeModel, error) {
	var out *ent.WakeModel
	gone := ""
	err := s.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		gone = ""
		// Writing first locks the row against selecting it for a product.
		n, err := c.WakeModel.Update().Where(wakemodel.ID(id)).SetUpdatedAt(now()).Save(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrNoModel
		}
		m, err := c.WakeModel.Get(ctx, id)
		if err != nil {
			return err
		}
		u := c.WakeModel.UpdateOne(m)
		if notes != nil {
			u.SetNotes(*notes)
		}
		if state != nil && *state != m.State {
			switch {
			case *state == wakemodel.StateReleased && m.State == wakemodel.StateDraft:
				if m.BlobKey == "" {
					return ErrNoFile
				}
			case *state == wakemodel.StateWithdrawn:
				used, err := c.VoiceProductSetting.Query().Where(voiceproductsetting.WakeModelID(id)).Exist(ctx)
				if err != nil {
					return err
				}
				if used {
					return ErrInUse
				}
				if err := cancelDelivery(ctx, c, id); err != nil {
					return err
				}
				gone = m.BlobKey
				u.SetBlobKey("")
				if err := s.trash.Discard(ctx, gone); err != nil {
					return err
				}
			default:
				return ErrState
			}
			u.SetState(*state)
		}
		out, err = u.Save(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.empty(ctx, gone)
	return out, nil
}

// cancelDelivery cancels the commands that wait to send a model to a device.
func cancelDelivery(ctx context.Context, c *ent.Client, id uuid.UUID) error {
	return c.PendingCommand.Update().Where(pendingcommand.SubjectID(id),
		pendingcommand.StatusEQ(pendingcommand.StatusPending)).
		SetStatus(pendingcommand.StatusCancelled).SetFinishedAt(now()).Exec(ctx)
}

// ProductSettings is what a product does about wake words.
type ProductSettings struct {
	// ModelID is zero while none is chosen: the devices use the word built into
	// their firmware.
	ModelID     uuid.UUID
	Sensitivity string
	SecondCheck bool
}

// Settings returns those of a product.
func (s *Service) Settings(ctx context.Context, productID uuid.UUID) (ProductSettings, error) {
	c := s.store.Client(ctx)
	if err := voiceProduct(ctx, c, productID); err != nil {
		return ProductSettings{}, err
	}
	return productSettings(ctx, c, productID)
}

func productSettings(ctx context.Context, c *ent.Client, productID uuid.UUID) (ProductSettings, error) {
	out := ProductSettings{Sensitivity: Medium}
	row, err := c.VoiceProductSetting.Query().Where(voiceproductsetting.ProductID(productID)).Only(ctx)
	if ent.IsNotFound(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if row.WakeModelID != nil {
		out.ModelID = *row.WakeModelID
	}
	out.Sensitivity, out.SecondCheck = string(row.WakeSensitivity), row.WakeSecondCheck
	return out, nil
}

// SetSettings replaces those of a product. then runs in the same transaction.
// It may be run again when somebody else was creating the row at the same time.
func (s *Service) SetSettings(ctx context.Context, productID uuid.UUID, in ProductSettings, then func(context.Context) error) error {
	do := func(ctx context.Context, c *ent.Client) error {
		if err := voiceProduct(ctx, c, productID); err != nil {
			return err
		}
		if in.ModelID != uuid.Nil {
			// Writing first locks the row against a withdrawal.
			n, err := c.WakeModel.Update().Where(wakemodel.ID(in.ModelID), wakemodel.StateEQ(wakemodel.StateReleased),
				wakemodel.HasWakeWordWith(wakeword.ProductID(productID))).SetUpdatedAt(now()).Save(ctx)
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrNotSelectable
			}
		}
		sensitivity := voiceproductsetting.WakeSensitivity(in.Sensitivity)
		u := c.VoiceProductSetting.Update().Where(voiceproductsetting.ProductID(productID)).
			SetWakeSensitivity(sensitivity).SetWakeSecondCheck(in.SecondCheck)
		if in.ModelID == uuid.Nil {
			u.ClearWakeModelID()
		} else {
			u.SetWakeModelID(in.ModelID)
		}
		n, err := u.Save(ctx)
		if err == nil && n == 0 {
			err = c.VoiceProductSetting.Create().SetProductID(productID).SetNillableWakeModelID(optional(in.ModelID)).
				SetWakeSensitivity(sensitivity).SetWakeSecondCheck(in.SecondCheck).Exec(ctx)
		}
		if err != nil {
			return err
		}
		return then(ctx)
	}
	err := s.store.WithTx(ctx, do)
	if store.IsDuplicate(err) {
		err = s.store.WithTx(ctx, do)
	}
	return err
}
