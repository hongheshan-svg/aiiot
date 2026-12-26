package adminapi

// Wake words: the words of products and the versions of their models, what
// became of wake-ups, and what has been recorded with consent.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakemodel"
	entwakeword "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/wakeword"
	"github.com/hongheshan-svg/aiiot/internal/wakeword"
)

const (
	wordNotFound   = "wake_word.not_found"
	modelNotFound  = "wake_model.not_found"
	sampleNotFound = "wake_recording.not_found"
	notDeliverable = "wake_model.not_deliverable"

	maxWakeText      = 32
	maxWakeNotes     = 2000
	maxWakeModelFile = 16 << 20
	// assetsEngine is a whole assets pack of the firmware with a model in it,
	// the only kind that the present firmware can load.
	assetsEngine = "multinet_assets"
	// assetsURLTTL is how long the address of a pack works: the firmware
	// downloads it when it next starts.
	assetsURLTTL = maxTTL * time.Second
)

var (
	versionRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	kindRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,31}$`)
)

type wakeModelBody struct {
	ID         uuid.UUID `json:"id"`
	WakeWordID uuid.UUID `json:"wake_word_id"`
	Version    string    `json:"version"`
	Engine     string    `json:"engine"`
	Chip       string    `json:"chip"`
	Notes      string    `json:"notes"`
	State      string    `json:"state"`
	// Size and SHA256 are those of the file; 0 and "" while there is none.
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func wakeModelView(m *ent.WakeModel) wakeModelBody {
	return wakeModelBody{ID: m.ID, WakeWordID: m.WakeWordID, Version: m.Version, Engine: m.Engine, Chip: m.Chip,
		Notes: m.Notes, State: string(m.State), Size: m.Size, SHA256: m.Sha256,
		CreatedAt: m.CreatedAt.UTC(), UpdatedAt: m.UpdatedAt.UTC()}
}

type wakeWordBody struct {
	ID        uuid.UUID       `json:"id"`
	ProductID uuid.UUID       `json:"product_id"`
	Text      string          `json:"text"`
	Language  string          `json:"language"`
	Status    string          `json:"status"`
	Models    []wakeModelBody `json:"models"`
	CreatedAt time.Time       `json:"created_at"`
}

func wakeWordView(w *ent.WakeWord, models []*ent.WakeModel) wakeWordBody {
	out := wakeWordBody{ID: w.ID, ProductID: w.ProductID, Text: w.Text, Language: w.Language, Status: string(w.Status),
		Models: []wakeModelBody{}, CreatedAt: w.CreatedAt.UTC()}
	for _, m := range models {
		out.Models = append(out.Models, wakeModelView(m))
	}
	return out
}

type wakeWordList struct {
	Items []wakeWordBody `json:"items"`
}

type newWakeWord struct {
	Text     *string `json:"text"`
	Language *string `json:"language"`
}

func (b *newWakeWord) Validate(f *rest.Fields) {
	if f.Required("text", b.Text) {
		*b.Text = strings.TrimSpace(*b.Text)
		switch n := utf8.RuneCountInString(*b.Text); {
		case n == 0:
			f.Add("text", iam.Required)
		case n > maxWakeText:
			f.Add("text", iam.TooLong)
		case strings.ContainsFunc(*b.Text, unicode.IsControl):
			f.Add("text", iam.InvalidFormat)
		}
	}
	if f.Required("language", b.Language) {
		if *b.Language = core.ParseLanguage(*b.Language); *b.Language == "" {
			f.Add("language", iam.InvalidFormat)
		}
	}
}

type wakeWordUpdate struct {
	Status *string `json:"status"`
}

func (b *wakeWordUpdate) Validate(f *rest.Fields) {
	if f.Required("status", b.Status) && !slices.Contains([]string{"active", "retired"}, *b.Status) {
		f.Add("status", iam.NotAllowed)
	}
}

type newWakeModel struct {
	Version *string `json:"version"`
	Engine  *string `json:"engine"`
	Chip    *string `json:"chip"`
	Notes   *string `json:"notes"`
}

func (b *newWakeModel) Validate(f *rest.Fields) {
	for _, m := range []struct {
		name string
		v    *string
		re   *regexp.Regexp
	}{{"version", b.Version, versionRE}, {"engine", b.Engine, kindRE}, {"chip", b.Chip, kindRE}} {
		if f.Required(m.name, m.v) && !m.re.MatchString(*m.v) {
			f.Add(m.name, iam.InvalidFormat)
		}
	}
	if b.Notes != nil {
		f.Length("notes", *b.Notes, 0, maxWakeNotes)
	}
}

type wakeModelUpdate struct {
	State *string `json:"state"`
	Notes *string `json:"notes"`
}

func (b *wakeModelUpdate) Validate(f *rest.Fields) {
	if b.State != nil && !slices.Contains([]string{"draft", "released", "withdrawn"}, *b.State) {
		f.Add("state", iam.NotAllowed)
	}
	if b.Notes != nil {
		f.Length("notes", *b.Notes, 0, maxWakeNotes)
	}
	if b.State == nil && b.Notes == nil {
		f.Add("state", iam.Required)
	}
}

type wakeSettingsBody struct {
	ModelID     *uuid.UUID `json:"model_id"`
	Sensitivity string     `json:"sensitivity"`
	SecondCheck bool       `json:"second_check"`
}

type wakeSettingsRequest struct {
	ModelID     *string `json:"model_id"`
	Sensitivity *string `json:"sensitivity"`
	SecondCheck *bool   `json:"second_check"`
	model       *uuid.UUID
}

func (b *wakeSettingsRequest) Validate(f *rest.Fields) {
	b.model = bodyID(f, "model_id", b.ModelID)
	if f.Required("sensitivity", b.Sensitivity) && !wakeword.ValidSensitivity(*b.Sensitivity) {
		f.Add("sensitivity", iam.NotAllowed)
	}
	if b.SecondCheck == nil {
		f.Add("second_check", iam.Required)
	}
}

func wakeSettingsView(s wakeword.ProductSettings) wakeSettingsBody {
	out := wakeSettingsBody{Sensitivity: s.Sensitivity, SecondCheck: s.SecondCheck}
	if s.ModelID != uuid.Nil {
		out.ModelID = &s.ModelID
	}
	return out
}

type wakeCounts struct {
	Wakes           int64 `json:"wakes"`
	FollowedSpeech  int64 `json:"followed_by_speech"`
	FollowedSilence int64 `json:"followed_by_nothing"`
	CheckAccepted   int64 `json:"second_check_accepted"`
	CheckRejected   int64 `json:"second_check_rejected"`
	CheckFailed     int64 `json:"second_check_failed"`
}

func (c *wakeCounts) add(r *ent.WakeStat) {
	c.Wakes += r.Wakes
	c.FollowedSpeech += r.FollowedSpeech
	c.FollowedSilence += r.FollowedSilence
	c.CheckAccepted += r.CheckAccepted
	c.CheckRejected += r.CheckRejected
	c.CheckFailed += r.CheckFailed
}

type wakeStatRow struct {
	Day             string `json:"day"`
	ModelVersion    string `json:"model_version"`
	FirmwareVersion string `json:"firmware_version"`
	Sensitivity     string `json:"sensitivity"`
	wakeCounts
}

type wakeStatistics struct {
	From   string        `json:"from"`
	To     string        `json:"to"`
	Items  []wakeStatRow `json:"items"`
	Totals wakeCounts    `json:"totals"`
}

type wakeRecordings struct {
	ConsentingDevices int `json:"consenting_devices"`
	// SecondCheckDevices are those whose owner agrees to the second check.
	SecondCheckDevices int   `json:"second_check_devices"`
	Recordings         int   `json:"recordings"`
	Bytes              int64 `json:"bytes"`
}

type wakeSampleBody struct {
	ID           uuid.UUID `json:"id"`
	Language     string    `json:"language"`
	ModelVersion string    `json:"model_version"`
	Sensitivity  string    `json:"sensitivity"`
	DurationMS   int64     `json:"duration_ms"`
	CreatedAt    time.Time `json:"created_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	// Audio is a WAV file; only in the answer to an export.
	Audio []byte `json:"audio,omitempty"`
}

// A recording names neither its device nor anybody.
func wakeSampleView(s *ent.WakeSample) wakeSampleBody {
	return wakeSampleBody{ID: s.ID, Language: s.Language, ModelVersion: s.ModelVersion, Sensitivity: s.Sensitivity,
		DurationMS: s.DurationMs, CreatedAt: s.CreatedAt.UTC(), ExpiresAt: s.ExpiresAt.UTC()}
}

// deliver queues the command that has a device load the assets pack of the
// product's model.
func deliver(c *Call, d *Deps, wakes *wakeword.Service, id uuid.UUID, o *commandOptions) (rest.Response, error) {
	ctx := c.Context()
	t, err := commandTarget(ctx, d, id)
	if err != nil {
		return rest.Response{}, err
	}
	no := rest.E(http.StatusConflict, notDeliverable)
	settings, err := wakes.Settings(ctx, t.device.ProductID)
	if err != nil {
		return rest.Response{}, refuse(err)
	}
	if settings.ModelID == uuid.Nil {
		return rest.Response{}, no
	}
	m, err := wakes.Model(ctx, settings.ModelID)
	if err != nil {
		return rest.Response{}, refuse(err)
	}
	spec, ok := t.model.Service(wakeword.AssetsTool)
	if m.State != wakemodel.StateReleased || m.Engine != assetsEngine || !ok {
		return rest.Response{}, no
	}
	// The name of the argument is what the device says it takes.
	var schema struct {
		Properties map[string]struct {
			Type string `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(spec.InputSchema, &schema); err != nil || len(schema.Properties) != 1 {
		return rest.Response{}, no
	}
	address, err := d.Infra.Blob.SignedURL(ctx, m.BlobKey, assetsURLTTL)
	if err != nil {
		return rest.Response{}, err
	}
	if u, err := url.Parse(address); err != nil || u.Host == "" {
		return rest.Response{}, no // a device cannot fetch this
	}
	arguments := map[string]string{}
	for name := range schema.Properties {
		arguments[name] = address
	}
	raw, err := json.Marshal(arguments)
	if err != nil {
		return rest.Response{}, err
	}
	o.subject = m.ID
	return send(c, d, t, o, core.ServiceCall{Service: wakeword.AssetsTool, Arguments: raw},
		map[string]any{"service": wakeword.AssetsTool, "wake_model_id": m.ID.String()})
}

type wakeDelivery struct{ commandOptions }

func (b *wakeDelivery) Validate(f *rest.Fields) { b.check(f) }

func init() {
	register(func(rt *Routes, d *Deps) {
		wakes := wakeword.For(d.Infra, nil)

		rt.Tenant(http.MethodGet, "/products/{product_id}/wake-words", iam.ProductRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			words, err := wakes.Words(c.Context(), id)
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			out := wakeWordList{Items: []wakeWordBody{}}
			for _, w := range words {
				out.Items = append(out.Items, wakeWordView(w.WakeWord, w.Models))
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodPost, "/products/{product_id}/wake-words", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in newWakeWord
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			var out *ent.WakeWord
			err = change(c, d, "wake_word.create", "wake_word", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				if out, err = wakes.AddWord(ctx, id, *in.Text, *in.Language); err != nil {
					return uuid.Nil, nil, err
				}
				return out.ID, map[string]any{"product_id": id.String(), "text": out.Text, "language": out.Language}, nil
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.Created(wakeWordView(out, nil))
		})

		rt.Tenant(http.MethodPatch, "/wake-words/{wake_word_id}", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("wake_word_id", wordNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in wakeWordUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			var out *ent.WakeWord
			err = change(c, d, "wake_word.update", "wake_word", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				out, err = wakes.SetWordStatus(ctx, id, entwakeword.Status(*in.Status))
				return id, map[string]any{"status": *in.Status}, err
			})
			if err != nil {
				return rest.Response{}, err
			}
			words, err := wakes.Words(c.Context(), out.ProductID)
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			for _, w := range words {
				if w.ID == id {
					return rest.OK(wakeWordView(w.WakeWord, w.Models))
				}
			}
			return rest.OK(wakeWordView(out, nil))
		})

		rt.Tenant(http.MethodPost, "/wake-words/{wake_word_id}/models", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("wake_word_id", wordNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in newWakeModel
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			notes := ""
			if in.Notes != nil {
				notes = *in.Notes
			}
			var out *ent.WakeModel
			err = change(c, d, "wake_model.create", "wake_model", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				out, err = wakes.AddModel(ctx, id, wakeword.NewModel{Version: *in.Version, Engine: *in.Engine, Chip: *in.Chip, Notes: notes})
				if err != nil {
					return uuid.Nil, nil, err
				}
				return out.ID, map[string]any{"version": out.Version, "engine": out.Engine, "chip": out.Chip}, nil
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.Created(wakeModelView(out))
		})

		rt.Tenant(http.MethodPut, "/wake-models/{model_id}/file", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("model_id", modelNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			file, err := c.File("file", maxWakeModelFile, "upload.too_large")
			if err != nil {
				return rest.Response{}, err
			}
			out, err := wakes.Upload(c.Context(), id, file, func(ctx context.Context) error {
				return d.IAM.Audit(ctx, event(c, "wake_model.upload", "wake_model", id, map[string]any{"size": len(file)}))
			})
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			return rest.OK(wakeModelView(out))
		})

		rt.Tenant(http.MethodPatch, "/wake-models/{model_id}", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("model_id", modelNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in wakeModelUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			var out *ent.WakeModel
			err = change(c, d, "wake_model.update", "wake_model", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				out, err = wakes.ChangeModel(ctx, id, (*wakemodel.State)(in.State), in.Notes)
				return id, changedMembers(c), err
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(wakeModelView(out))
		})

		rt.Tenant(http.MethodGet, "/products/{product_id}/wake-settings", iam.ProductRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			s, err := wakes.Settings(c.Context(), id)
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			return rest.OK(wakeSettingsView(s))
		})

		rt.Tenant(http.MethodPut, "/products/{product_id}/wake-settings", iam.ProductManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in wakeSettingsRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			s := wakeword.ProductSettings{Sensitivity: *in.Sensitivity, SecondCheck: *in.SecondCheck}
			if in.model != nil {
				s.ModelID = *in.model
			}
			err = wakes.SetSettings(c.Context(), id, s, func(ctx context.Context) error {
				v := wakeSettingsView(s)
				return d.IAM.Audit(ctx, event(c, "product.wake_settings", "product", id,
					map[string]any{"model_id": v.ModelID, "sensitivity": v.Sensitivity, "second_check": v.SecondCheck}))
			})
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			return rest.OK(wakeSettingsView(s))
		})

		rt.Tenant(http.MethodGet, "/products/{product_id}/wake-statistics", iam.UsageRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			t, _, err := d.IAM.Tenant(c.Context(), c.Tenant)
			if err != nil {
				return rest.Response{}, err
			}
			zone, err := time.LoadLocation(t.Timezone)
			if err != nil {
				zone = time.UTC
			}
			y, m, day := time.Now().In(zone).Date()
			today := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
			var from, to time.Time
			err = parameters(func(f *rest.Fields) {
				to = queryDay(c, f, "to", today)
				from = queryDay(c, f, "from", to.AddDate(0, 0, -29))
				if len(f.List()) == 0 && (from.After(to) || to.Sub(from) >= maxUsageDays*24*time.Hour) {
					f.Add("from", outOfRange)
				}
			})
			if err != nil {
				return rest.Response{}, err
			}
			out := wakeStatistics{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Items: []wakeStatRow{}}
			rows, err := wakes.Statistics(c.Context(), id, out.From, out.To)
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			for _, r := range rows {
				row := wakeStatRow{Day: r.Day, ModelVersion: r.ModelVersion, FirmwareVersion: r.FirmwareVersion, Sensitivity: r.Sensitivity}
				row.add(r)
				out.Totals.add(r)
				out.Items = append(out.Items, row)
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodGet, "/products/{product_id}/wake-recordings", iam.ProductRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			n, err := wakes.Collected(c.Context(), id)
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			return rest.OK(wakeRecordings{ConsentingDevices: n.ConsentingDevices, SecondCheckDevices: n.CheckConsentingDevices, Recordings: n.Recordings, Bytes: n.Bytes})
		})

		rt.Tenant(http.MethodGet, "/products/{product_id}/wake-samples", iam.WakeRecordingExport, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("product_id", productNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("wake-samples", id.String())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := wakes.Samples(c.Context(), id, page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			list, err := rest.Paginate(page, rows, func(s *ent.WakeSample) uuid.UUID { return s.ID }, wakeSampleView)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodGet, "/wake-samples/{sample_id}", iam.WakeRecordingExport, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("sample_id", sampleNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			row, wav, err := wakes.Export(c.Context(), id)
			if err != nil {
				return rest.Response{}, refuse(err)
			}
			// No audio leaves without its entry.
			if err := d.IAM.Audit(c.Context(), event(c, "wake_recording.export", "wake_sample", id, map[string]any{})); err != nil {
				return rest.Response{}, err
			}
			out := wakeSampleView(row)
			out.Audio = wav
			return rest.OK(out)
		})

		rt.Tenant(http.MethodPost, "/devices/{device_id}/wake-model", iam.DeviceControl, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("device_id", deviceNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in wakeDelivery
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return command(c, func() (rest.Response, error) {
				return deliver(c, d, wakes, id, &in.commandOptions)
			}, id.String(), "wake-model")
		})
	})
}
