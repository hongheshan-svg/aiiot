package appapi

// What the handlers share.

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/account"
	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/blobtrash"
	"github.com/hongheshan-svg/aiiot/internal/character"
	"github.com/hongheshan-svg/aiiot/internal/chat"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/devicecontrol"
	"github.com/hongheshan-svg/aiiot/internal/family"
	"github.com/hongheshan-svg/aiiot/internal/imagestore"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/push"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
	"github.com/hongheshan-svg/aiiot/internal/voicelib"
	"github.com/hongheshan-svg/aiiot/internal/voiceprint"
)

type services struct {
	devices    *device.Registry
	control    *devicecontrol.Control
	characters *character.Service
	voices     voicelib.Library
	clones     *voiceclone.Service // nil without a way to open the vendors
	family     *family.Service
	chats      *chat.Service
	images     *imagestore.Store
	accounts   *account.Deleter
	// voiceprints of the family, and who has the service that makes them.
	voiceprints voiceprint.Service
	push        *push.Service
	trash       blobtrash.Bin
}

func newServices(d *Deps) services {
	inf := d.Infra
	log := inf.Log.With("component", "api")
	devices := device.New(inf.Store, inf.KV, device.Options{Now: d.Now})
	trash := blobtrash.Bin{Store: inf.Store, Blob: inf.Blob, Log: log}
	s := services{
		trash:   trash,
		devices: devices,
		control: devicecontrol.New(inf.Store, devices, inf.Bus, log, d.CallTimeout),
		voices:  voicelib.Library{Store: inf.Store, Trash: trash},
		family:  &family.Service{Store: inf.Store, Moderate: d.Moderator},
		chats:   &chat.Service{Store: inf.Store, Trash: trash},
		images:  imagestore.New(inf.Store, inf.Blob, log, d.Now),
	}
	if s.voiceprints = d.Voiceprints; s.voiceprints != nil {
		s.family.Changed = s.voiceprints.Changed
	}
	var cfg config.Push
	if inf.Config != nil {
		cfg = inf.Config.Push
	}
	var err error
	// Without metrics to register there is nothing that can fail.
	if s.push, err = push.New(inf.Store, push.Options{Config: cfg, Log: log, Now: d.Now}); err != nil {
		panic(err)
	}
	if d.OpenSecret != nil && d.CloneVendors != nil && inf.Blob != nil {
		o := voiceclone.Options{Log: log, Now: d.Now}
		if c := inf.Config; c != nil {
			o.Retention, o.Quarantine = c.Voice.CloneRecordingRetention, 2*c.Voice.SettingsMaxAge
		}
		// Without metrics to register there is nothing that can fail.
		if s.clones, err = voiceclone.New(trash, d.OpenSecret, d.CloneVendors, o); err != nil {
			panic(err)
		}
	}
	s.characters = &character.Service{Store: inf.Store, Voices: s.voices, Moderate: d.Moderator}
	s.accounts = &account.Deleter{Store: inf.Store, IAM: d.IAM, Devices: s.devices, Characters: s.characters,
		Voices: s.voices, Family: s.family, Chats: s.chats, Images: s.images, Trash: trash}
	return s
}

// avatar turns the avatar_url of a request into what is stored; nil stays nil.
func (d *Deps) avatar(ctx context.Context, userID uuid.UUID, address *string) (*string, error) {
	if address == nil {
		return nil, nil
	}
	ref, err := d.svc.images.Reference(ctx, userID, "avatar_url", *address)
	if err != nil {
		return nil, err
	}
	return &ref, nil
}

// address renders a stored avatar_url, which may be null.
func (d *Deps) address(ctx context.Context, stored string) (*string, error) {
	u, err := d.svc.images.URL(ctx, stored)
	if err != nil {
		return nil, err
	}
	return nullable(u), nil
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

// pageEach renders rows into a page; a rendering may fail.
func pageEach[R, T any](p rest.Page, rows []R, id func(R) uuid.UUID, view func(R) (T, error)) (rest.List[T], error) {
	var failed error
	out, err := rest.Paginate(p, rows, id, func(r R) T {
		v, verr := view(r)
		if verr != nil {
			failed = verr
		}
		return v
	})
	if err == nil {
		err = failed
	}
	return out, err
}

// twoParts pages a list made of two parts, one after the other, each ordered by
// id on its own. It returns the page, bound to the part that its last row is in,
// and up to p.Fetch() rows.
func twoParts[R any](c *UserCall, list string, first, second func(after uuid.UUID, limit int) ([]R, error),
	filters ...string) (p rest.Page, rows []R, err error) {
	parts := []string{"first", "second"}
	p, part, err := c.PageParts(list, parts, append([]string{c.User.ID.String()}, filters...)...)
	if err != nil {
		return p, nil, err
	}
	// inFirst is how many of the rows are of the first part.
	inFirst, after := 0, p.After
	if part == 0 {
		if rows, err = first(after, p.Fetch()); err != nil {
			return p, nil, err
		}
		inFirst, after = len(rows), uuid.Nil
	}
	if len(rows) < p.Fetch() {
		more, err := second(after, p.Fetch()-len(rows))
		if err != nil {
			return p, nil, err
		}
		rows = append(rows, more...)
	}
	if len(rows) > p.Limit {
		name := parts[0]
		if p.Limit > inFirst {
			name = parts[1]
		}
		p = p.Part(name)
	}
	return p, rows, nil
}
