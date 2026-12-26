package adminapi

// The speaker slots a tenant or the platform has bought from a vendor that
// clones voices into them. Nothing here reaches anybody's recording or voice.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
)

const maxVoiceSlots = 1000

var speakerIDRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type voiceSlots struct {
	// Supported: the vendor of the set-up clones voices into slots.
	Supported  bool     `json:"supported"`
	SpeakerIDs []string `json:"speaker_ids"`
	Total      int      `json:"total"`
	Used       int      `json:"used"`
	Free       int      `json:"free"`
	Spent      int      `json:"spent"`
	Retired    int      `json:"retired"`
}

type voiceSlotList struct {
	SpeakerIDs *[]string `json:"speaker_ids"`
}

func (b *voiceSlotList) Validate(f *rest.Fields) {
	if b.SpeakerIDs == nil {
		f.Add("speaker_ids", iam.Required)
		return
	}
	list := *b.SpeakerIDs
	if len(list) > maxVoiceSlots {
		f.Add("speaker_ids", iam.TooLong)
		return
	}
	seen := map[string]bool{}
	for _, id := range list {
		if !speakerIDRE.MatchString(id) || seen[id] {
			f.Add("speaker_ids", iam.InvalidFormat)
			return
		}
		seen[id] = true
	}
}

// slotsOf is the set-up of the path at the level of the operation, and whether
// its vendor has slots.
func slotsOf(c *Call, d *Deps, platform bool) (*ent.ProviderCredential, bool, error) {
	id, err := c.PathID("credential_id", credentialNotFound)
	if err != nil {
		return nil, false, err
	}
	row, err := d.Infra.Store.Client(c.Context()).ProviderCredential.Query().
		Where(level(platform), providercredential.ID(id)).Only(c.Context())
	if err != nil {
		return nil, false, rest.Visible(err, credentialNotFound)
	}
	if row.Kind != providercredential.KindTts || d.OpenSecret == nil || d.CloneVendors == nil {
		return row, false, nil
	}
	// A set-up that cannot be opened has no slots to show.
	secret, err := d.OpenSecret(row)
	if err != nil {
		return row, false, nil
	}
	raw, err := json.Marshal(row.Config)
	if err != nil {
		return nil, false, err
	}
	v, err := d.CloneVendors(c.Context(), row.Provider, raw, secret)
	return row, err == nil && v != nil && v.NeedsSlots(), nil
}

func slotsView(ctx context.Context, d *Deps, id uuid.UUID, supported bool) (rest.Response, error) {
	ids, n, err := voiceclone.Slots(ctx, d.Infra.Store, id)
	if err != nil {
		return rest.Response{}, err
	}
	return rest.OK(voiceSlots{Supported: supported, SpeakerIDs: slices.Clip(ids),
		Total: n.Total, Used: n.Used, Free: n.Free, Spent: n.Spent, Retired: n.Retired})
}

func voiceSlotRoutes(rt *Routes, d *Deps, platform bool) {
	prefix, read, manage := "", iam.CredentialRead, iam.CredentialManage
	add := rt.Tenant
	if platform {
		prefix, read, manage = "/platform", iam.PlatformServiceManage, iam.PlatformServiceManage
		add = rt.Platform
	}
	path := prefix + "/provider-credentials/{credential_id}/voice-slots"

	add(http.MethodGet, path, read, func(c *Call) (rest.Response, error) {
		row, supported, err := slotsOf(c, d, platform)
		if err != nil {
			return rest.Response{}, err
		}
		return slotsView(c.Context(), d, row.ID, supported)
	})

	add(http.MethodPut, path, manage, func(c *Call) (rest.Response, error) {
		var in voiceSlotList
		if err := c.Decode(&in); err != nil {
			return rest.Response{}, err
		}
		row, supported, err := slotsOf(c, d, platform)
		if err != nil {
			return rest.Response{}, err
		}
		if !supported {
			return rest.Response{}, rest.E(http.StatusConflict, "credential.no_voice_slots")
		}
		tenant := uuid.Nil
		if !platform {
			tenant = c.Tenant
		}
		err = d.Infra.Store.WithTx(c.Context(), func(ctx context.Context, _ *ent.Client) error {
			if err := voiceclone.SetSlots(ctx, d.Infra.Store, tenant, row.ID, *in.SpeakerIDs); err != nil {
				return err
			}
			return d.IAM.Audit(ctx, event(c, "credential.voice_slots", "provider_credential", row.ID,
				map[string]any{"count": len(*in.SpeakerIDs)}))
		})
		if errors.Is(err, voiceclone.ErrSlotTaken) {
			err = rest.E(http.StatusConflict, "credential.voice_slot_taken")
		}
		if err != nil {
			return rest.Response{}, err
		}
		return slotsView(c.Context(), d, row.ID, true)
	})
}

func init() {
	register(func(rt *Routes, d *Deps) {
		voiceSlotRoutes(rt, d, false)
		voiceSlotRoutes(rt, d, true)
	})
}
