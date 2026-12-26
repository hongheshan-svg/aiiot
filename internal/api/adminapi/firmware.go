package adminapi

// The firmware library, the campaigns and the upgrade of one device. The rules
// are those of package firmware.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entfirmware "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
)

const (
	firmwareNotFound = "firmware.not_found"
	campaignNotFound = "firmware.campaign_not_found"
	firmwareTooLarge = "firmware.too_large"
)

type firmwareBody struct {
	ID           uuid.UUID         `json:"id"`
	ProductID    uuid.UUID         `json:"product_id"`
	Version      string            `json:"version"`
	Component    string            `json:"component"`
	BoardType    string            `json:"board_type"`
	Kind         string            `json:"kind"`
	Chip         string            `json:"chip"`
	ProjectName  string            `json:"project_name"`
	MinVersion   string            `json:"min_version"`
	Size         int64             `json:"size"`
	SHA256       string            `json:"sha256"`
	ReleaseNotes map[string]string `json:"release_notes"`
	Status       string            `json:"status"`
	ReleasedAt   *time.Time        `json:"released_at"`
	CreatedAt    time.Time         `json:"created_at"`
}

func firmwareView(f *ent.Firmware) firmwareBody {
	notes := f.ReleaseNotes
	if notes == nil {
		notes = map[string]string{}
	}
	return firmwareBody{ID: f.ID, ProductID: f.ProductID, Version: f.Version, Component: f.Component,
		BoardType: f.BoardType, Kind: f.Kind, Chip: f.Chip, ProjectName: f.ProjectName, MinVersion: f.MinVersion,
		Size: f.Size, SHA256: f.Sha256, ReleaseNotes: notes, Status: string(f.Status), ReleasedAt: utc(f.ReleasedAt),
		CreatedAt: f.CreatedAt.UTC()}
}

type campaignBody struct {
	ID             uuid.UUID    `json:"id"`
	Name           string       `json:"name"`
	Firmware       firmwareBody `json:"firmware"`
	Target         string       `json:"target"`
	Percent        int          `json:"percent"`
	DeviceIDs      []uuid.UUID  `json:"device_ids"`
	Reinstall      bool         `json:"reinstall"`
	Restart        bool         `json:"restart"`
	WindowStart    string       `json:"window_start"`
	WindowEnd      string       `json:"window_end"`
	Timezone       string       `json:"timezone"`
	FailurePercent int          `json:"failure_percent"`
	FailureMinimum int          `json:"failure_minimum"`
	Status         string       `json:"status"`
	PauseReason    string       `json:"pause_reason"`
	StartedAt      *time.Time   `json:"started_at"`
	FinishedAt     *time.Time   `json:"finished_at"`
	CreatedAt      time.Time    `json:"created_at"`
	Progress       *progress    `json:"progress,omitempty"`
}

type progress struct {
	Pending      int            `json:"pending"`
	Offered      int            `json:"offered"`
	Downloading  int            `json:"downloading"`
	Succeeded    int            `json:"succeeded"`
	Failed       int            `json:"failed"`
	Cancelled    int            `json:"cancelled"`
	Tried        int            `json:"tried"`
	Unsuccessful int            `json:"unsuccessful"`
	InsecureLink int            `json:"insecure_link"`
	Unusable     int            `json:"unusable_address"`
	Unverified   int            `json:"unverified"`
	Failures     map[string]int `json:"failures"`
}

func campaignView(k *ent.OTACampaign) campaignBody {
	ids := k.DeviceIds
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return campaignBody{ID: k.ID, Name: k.Name, Firmware: firmwareView(k.Edges.Firmware), Target: string(k.Target),
		Percent: k.Percent, DeviceIDs: ids, Reinstall: k.Reinstall, Restart: k.Restart, WindowStart: k.WindowStart,
		WindowEnd: k.WindowEnd, Timezone: k.Timezone, FailurePercent: k.FailurePercent,
		FailureMinimum: k.FailureMinimum, Status: string(k.Status), PauseReason: k.PauseReason,
		StartedAt: utc(k.StartedAt), FinishedAt: utc(k.FinishedAt), CreatedAt: k.CreatedAt.UTC()}
}

type upgradeBody struct {
	ID          uuid.UUID  `json:"id"`
	DeviceID    uuid.UUID  `json:"device_id"`
	FirmwareID  uuid.UUID  `json:"firmware_id"`
	CampaignID  *uuid.UUID `json:"campaign_id"`
	Component   string     `json:"component"`
	Source      string     `json:"source"`
	FromVersion string     `json:"from_version"`
	ToVersion   string     `json:"to_version"`
	Status      string     `json:"status"`
	Force       bool       `json:"force"`
	Attempts    int        `json:"attempts"`
	Error       string     `json:"error"`
	RequestedAt time.Time  `json:"requested_at"`
	RestartedAt *time.Time `json:"restarted_at"`
	OfferedAt   *time.Time `json:"offered_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

func upgradeView(r *ent.OTARecord) upgradeBody {
	return upgradeBody{ID: r.ID, DeviceID: r.DeviceID, FirmwareID: r.FirmwareID, CampaignID: r.CampaignID,
		Component: r.Component, Source: string(r.Source), FromVersion: r.FromVersion, ToVersion: r.ToVersion,
		Status: string(r.Status), Force: r.Force, Attempts: r.Attempts, Error: r.Error,
		RequestedAt: r.RequestedAt.UTC(), RestartedAt: utc(r.RestartedAt), OfferedAt: utc(r.OfferedAt),
		FinishedAt: utc(r.FinishedAt)}
}

type notesUpdate struct {
	ReleaseNotes map[string]string `json:"release_notes"`
}

func (b *notesUpdate) Validate(f *rest.Fields) {
	if b.ReleaseNotes == nil {
		f.Add("release_notes", iam.Required)
	}
}

type newCampaign struct {
	Name           *string     `json:"name"`
	FirmwareID     *string     `json:"firmware_id"`
	Target         *string     `json:"target"`
	Percent        *int        `json:"percent"`
	DeviceIDs      []uuid.UUID `json:"device_ids"`
	Reinstall      bool        `json:"reinstall"`
	Restart        bool        `json:"restart"`
	WindowStart    *string     `json:"window_start"`
	WindowEnd      *string     `json:"window_end"`
	Timezone       *string     `json:"timezone"`
	FailurePercent *int        `json:"failure_percent"`
	FailureMinimum *int        `json:"failure_minimum"`
}

func (b *newCampaign) Validate(f *rest.Fields) {
	if f.Required("firmware_id", b.FirmwareID) {
		if _, err := uuid.Parse(*b.FirmwareID); err != nil {
			f.Add("firmware_id", iam.InvalidFormat)
		}
	}
	f.Required("target", b.Target)
}

type campaignUpdate struct {
	Name           *string `json:"name"`
	Percent        *int    `json:"percent"`
	FailurePercent *int    `json:"failure_percent"`
	FailureMinimum *int    `json:"failure_minimum"`
}

func (b *campaignUpdate) Validate(*rest.Fields) {}

type upgradeRequest struct {
	FirmwareID *string `json:"firmware_id"`
	Reinstall  bool    `json:"reinstall"`
}

func (b *upgradeRequest) Validate(f *rest.Fields) {
	if b.FirmwareID != nil {
		if _, err := uuid.Parse(*b.FirmwareID); err != nil {
			f.Add("firmware_id", iam.InvalidFormat)
		}
	}
}

// takesFirmware says whether the devices of a protocol can be upgraded.
func (d *Deps) takesFirmware(protocol string) bool {
	if d.Upgrades == nil {
		return false
	}
	_, ok := d.Upgrades(protocol)
	return ok
}

type firmwareVersion struct {
	ProductID uuid.UUID `json:"product_id"`
	Component string    `json:"component"`
	BoardType string    `json:"board_type"`
	Version   string    `json:"version"`
	Devices   int       `json:"devices"`
}

// firmwareVersions counts the active devices by what they run, of one product
// or, with uuid.Nil, of all. One query, over the combinations that there are.
func (d *Deps) firmwareVersions(ctx context.Context, product uuid.UUID) ([]firmwareVersion, error) {
	q := d.Infra.Store.Client(ctx).Device.Query().Where(entdevice.StatusEQ(entdevice.StatusActive))
	if product != uuid.Nil {
		q.Where(entdevice.ProductID(product))
	}
	var rows []struct {
		ProductID         uuid.UUID         `json:"product_id"`
		BoardType         string            `json:"board_type"`
		FirmwareVersion   string            `json:"firmware_version"`
		ComponentVersions map[string]string `json:"component_versions"`
		Count             int               `json:"count"`
	}
	err := q.GroupBy(entdevice.FieldProductID, entdevice.FieldBoardType, entdevice.FieldFirmwareVersion,
		entdevice.FieldComponentVersions).Aggregate(ent.Count()).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	counts := map[firmwareVersion]int{}
	for _, r := range rows {
		k := firmwareVersion{ProductID: r.ProductID, BoardType: r.BoardType, Version: r.FirmwareVersion}
		if k.Version != "" {
			counts[k] += r.Count
		}
		for component, version := range r.ComponentVersions {
			k.Component, k.Version = component, version
			if version != "" {
				counts[k] += r.Count
			}
		}
	}
	out := make([]firmwareVersion, 0, len(counts))
	for k, n := range counts {
		k.Devices = n
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b firmwareVersion) int {
		return cmp.Or(bytes.Compare(a.ProductID[:], b.ProductID[:]), cmp.Compare(a.Component, b.Component),
			cmp.Compare(a.BoardType, b.BoardType), cmp.Compare(a.Version, b.Version))
	})
	return out, nil
}

// poke asks a connected device to look for its upgrade now. One that is not
// connected does when it next starts or connects.
func (d *Deps) poke(ctx context.Context, device uuid.UUID) {
	if d.Downlink == nil {
		return
	}
	if err := d.Downlink.Send(ctx, device, core.FirmwareCheck{}); err != nil {
		d.Infra.Log.Debug("device not told of its upgrade", "device", device.String(), "error", err)
	}
}

func init() {
	register(registerLibrary)
	register(registerCampaigns)
	register(registerDeviceFirmware)
}

func registerLibrary(rt *Routes, d *Deps) {
	rt.Tenant(http.MethodGet, "/firmware", iam.FirmwareRead, func(c *Call) (rest.Response, error) {
		page, err := c.Page("firmware", "product_id", "status")
		if err != nil {
			return rest.Response{}, err
		}
		q := d.Infra.Store.Client(c.Context()).Firmware.Query().Where(entfirmware.IDGT(page.After))
		if v := c.Query("product_id"); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				return rest.Response{}, rest.Field("product_id", iam.InvalidFormat)
			}
			q.Where(entfirmware.ProductID(id))
		}
		if v := c.Query("status"); v != "" {
			if entfirmware.StatusValidator(entfirmware.Status(v)) != nil {
				return rest.Response{}, rest.Field("status", iam.NotAllowed)
			}
			q.Where(entfirmware.StatusEQ(entfirmware.Status(v)))
		}
		rows, err := q.Order(ent.Asc(entfirmware.FieldID)).Limit(page.Fetch()).All(c.Context())
		if err != nil {
			return rest.Response{}, err
		}
		list, err := rest.Paginate(page, rows, func(f *ent.Firmware) uuid.UUID { return f.ID }, firmwareView)
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(list)
	})

	rt.Tenant(http.MethodGet, "/firmware-limits", iam.FirmwareRead, func(*Call) (rest.Response, error) {
		return rest.OK(map[string]int64{"max_size": d.Firmware.MaxSize()})
	})

	rt.Tenant(http.MethodGet, "/firmware-versions", iam.FirmwareRead, func(c *Call) (rest.Response, error) {
		var product uuid.UUID
		if v := c.Query("product_id"); v != "" {
			var err error
			if product, err = uuid.Parse(v); err != nil {
				return rest.Response{}, rest.Field("product_id", iam.InvalidFormat)
			}
		}
		items, err := d.firmwareVersions(c.Context(), product)
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(map[string]any{"items": items})
	})

	rt.Tenant(http.MethodPost, "/firmware", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
		var file *firmware.File
		defer func() { file.Close() }()
		values, err := c.Upload("file", d.Firmware.MaxSize(), firmwareTooLarge, func(r io.Reader) (err error) {
			file, err = d.Firmware.Spool(r)
			return refuse(err)
		}, "product_id", "version", "component", "board_type", "kind", "chip", "project_name", "min_version",
			"release_notes")
		if err != nil {
			return rest.Response{}, err
		}
		product, err := uuid.Parse(values["product_id"])
		if err != nil {
			return rest.Response{}, rest.Field("product_id", iam.InvalidFormat)
		}
		var notes map[string]string
		if v := values["release_notes"]; v != "" {
			if err := json.Unmarshal([]byte(v), &notes); err != nil {
				return rest.Response{}, rest.Field("release_notes", iam.InvalidFormat)
			}
		}
		spec := firmware.Spec{ProductID: product, Version: values["version"], Component: values["component"],
			BoardType: values["board_type"], Kind: values["kind"], Chip: values["chip"],
			ProjectName: values["project_name"], MinVersion: values["min_version"], Notes: notes}
		// The file goes to the object store first, so this is not one
		// transaction with the audit entry; the unique version keeps a repeated
		// upload from making two.
		row, err := d.Firmware.Upload(c.Context(), spec, file)
		if err != nil {
			return rest.Response{}, refuse(err)
		}
		err = change(c, d, "firmware.upload", "firmware", func(context.Context) (uuid.UUID, map[string]any, error) {
			return row.ID, map[string]any{"version": row.Version, "component": row.Component,
				"board_type": row.BoardType, "sha256": row.Sha256}, nil
		})
		if err != nil {
			return rest.Response{}, err
		}
		return rest.Created(firmwareView(row))
	})

	one := func(method, suffix string, permission iam.Permission, action string,
		do func(c *Call, ctx context.Context, id uuid.UUID) (*ent.Firmware, error)) {
		rt.Tenant(method, "/firmware/{firmware_id}"+suffix, permission, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("firmware_id", firmwareNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var row *ent.Firmware
			if action == "" {
				if row, err = do(c, c.Context(), id); err != nil {
					return rest.Response{}, refuse(err)
				}
				return rest.OK(firmwareView(row))
			}
			err = change(c, d, action, "firmware", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
				row, err = do(c, ctx, id)
				return id, nil, err
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(firmwareView(row))
		})
	}
	one(http.MethodGet, "", iam.FirmwareRead, "", func(_ *Call, ctx context.Context, id uuid.UUID) (*ent.Firmware, error) {
		return d.Firmware.Get(ctx, id)
	})
	one(http.MethodPost, "/release", iam.FirmwareManage, "firmware.release",
		func(_ *Call, ctx context.Context, id uuid.UUID) (*ent.Firmware, error) {
			return d.Firmware.Release(ctx, id)
		})
	one(http.MethodPost, "/withdraw", iam.FirmwareManage, "firmware.withdraw",
		func(_ *Call, ctx context.Context, id uuid.UUID) (*ent.Firmware, error) {
			return d.Firmware.Withdraw(ctx, id)
		})

	rt.Tenant(http.MethodPatch, "/firmware/{firmware_id}", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("firmware_id", firmwareNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		var in notesUpdate
		if err := c.Decode(&in); err != nil {
			return rest.Response{}, err
		}
		var row *ent.Firmware
		err = change(c, d, "firmware.update", "firmware", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
			row, err = d.Firmware.SetNotes(ctx, id, in.ReleaseNotes)
			return id, changedMembers(c), err
		})
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(firmwareView(row))
	})

	rt.Tenant(http.MethodDelete, "/firmware/{firmware_id}", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("firmware_id", firmwareNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		err = change(c, d, "firmware.delete", "firmware", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
			return id, nil, d.Firmware.Delete(ctx, id)
		})
		if err != nil {
			return rest.Response{}, err
		}
		return rest.NoContent()
	})
}

// withProgress is a campaign with its figures.
func (d *Deps) withProgress(ctx context.Context, k *ent.OTACampaign) (campaignBody, error) {
	p, err := d.Firmware.Progress(ctx, k.ID)
	if err != nil {
		return campaignBody{}, err
	}
	out := campaignView(k)
	at := func(s otarecord.Status) int { return p.ByStatus[string(s)] }
	out.Progress = &progress{Pending: at(otarecord.StatusPending), Offered: at(otarecord.StatusOffered),
		Downloading: at(otarecord.StatusDownloading), Succeeded: at(otarecord.StatusSucceeded),
		Failed: at(otarecord.StatusFailed), Cancelled: at(otarecord.StatusCancelled), Tried: p.Tried,
		Unsuccessful: p.Failed, Failures: p.Failures, InsecureLink: p.Insecure, Unusable: p.Unusable,
		Unverified: at(otarecord.StatusUnverified)}
	return out, nil
}

func registerCampaigns(rt *Routes, d *Deps) {
	rt.Tenant(http.MethodGet, "/firmware-campaigns", iam.FirmwareRead, func(c *Call) (rest.Response, error) {
		page, err := c.Page("firmware-campaigns")
		if err != nil {
			return rest.Response{}, err
		}
		rows, err := d.Infra.Store.Client(c.Context()).OTACampaign.Query().Where(otacampaign.IDGT(page.After)).
			WithFirmware().Order(ent.Asc(otacampaign.FieldID)).Limit(page.Fetch()).All(c.Context())
		if err != nil {
			return rest.Response{}, err
		}
		list, err := rest.Paginate(page, rows, func(k *ent.OTACampaign) uuid.UUID { return k.ID }, campaignView)
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(list)
	})

	rt.Tenant(http.MethodPost, "/firmware-campaigns", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
		var in newCampaign
		if err := c.Decode(&in); err != nil {
			return rest.Response{}, err
		}
		return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
			var row *ent.OTACampaign
			err := change(c, d, "firmware.campaign.create", "firmware_campaign",
				func(ctx context.Context) (uuid.UUID, map[string]any, error) {
					q := firmware.CampaignSpec{Name: value(in.Name), FirmwareID: uuid.MustParse(*in.FirmwareID),
						Target: *in.Target, DeviceIDs: in.DeviceIDs, Reinstall: in.Reinstall, Restart: in.Restart,
						WindowStart: value(in.WindowStart), WindowEnd: value(in.WindowEnd), Timezone: value(in.Timezone),
						FailurePercent: in.FailurePercent, FailureMinimum: in.FailureMinimum}
					if in.Percent != nil {
						q.Percent = *in.Percent
					} else if q.Target == string(otacampaign.TargetPercent) {
						return uuid.Nil, nil, rest.Field("percent", iam.Required)
					}
					made, err := d.Firmware.CreateCampaign(ctx, q)
					if errors.Is(err, firmware.ErrNotFound) {
						return uuid.Nil, nil, rest.Field("firmware_id", iam.NotAllowed)
					}
					if err != nil {
						return uuid.Nil, nil, err
					}
					if row, err = d.Firmware.Campaign(ctx, made.ID); err != nil {
						return uuid.Nil, nil, err
					}
					return made.ID, map[string]any{"firmware_id": made.FirmwareID, "target": string(made.Target)}, nil
				})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.Created(campaignView(row))
		})
	})

	rt.Tenant(http.MethodGet, "/firmware-campaigns/{campaign_id}", iam.FirmwareRead, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("campaign_id", campaignNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		k, err := d.Firmware.Campaign(c.Context(), id)
		if err != nil {
			return rest.Response{}, refuse(err)
		}
		out, err := d.withProgress(c.Context(), k)
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(out)
	})

	// act changes a campaign and answers with it.
	act := func(method, suffix, action string, do func(c *Call, ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error)) {
		rt.Tenant(method, "/firmware-campaigns/{campaign_id}"+suffix, iam.FirmwareManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("campaign_id", campaignNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in campaignUpdate
			if method == http.MethodPatch {
				if err := c.Decode(&in); err != nil {
					return rest.Response{}, err
				}
				if c.EmptyObject() {
					return rest.Response{}, rest.Field("body", iam.Required)
				}
			}
			var row *ent.OTACampaign
			err = change(c, d, action, "firmware_campaign", func(ctx context.Context) (_ uuid.UUID, detail map[string]any, err error) {
				if method == http.MethodPatch {
					row, err = d.Firmware.UpdateCampaign(ctx, id, firmware.CampaignChange{Name: in.Name,
						Percent: in.Percent, FailurePercent: in.FailurePercent, FailureMinimum: in.FailureMinimum})
					return id, changedMembers(c), err
				}
				row, err = do(c, ctx, id)
				return id, nil, err
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(campaignView(row))
		})
	}
	act(http.MethodPatch, "", "firmware.campaign.update", nil)
	act(http.MethodPost, "/start", "firmware.campaign.start", func(_ *Call, ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error) {
		return d.Firmware.StartCampaign(ctx, id)
	})
	act(http.MethodPost, "/pause", "firmware.campaign.pause", func(_ *Call, ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error) {
		return d.Firmware.PauseCampaign(ctx, id)
	})
	act(http.MethodPost, "/resume", "firmware.campaign.resume", func(_ *Call, ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error) {
		return d.Firmware.ResumeCampaign(ctx, id)
	})
	act(http.MethodPost, "/end", "firmware.campaign.end", func(_ *Call, ctx context.Context, id uuid.UUID) (*ent.OTACampaign, error) {
		return d.Firmware.EndCampaign(ctx, id)
	})

	rt.Tenant(http.MethodGet, "/firmware-campaigns/{campaign_id}/devices", iam.FirmwareRead, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("campaign_id", campaignNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		page, err := c.Page("firmware-campaign-devices/"+id.String(), "status")
		if err != nil {
			return rest.Response{}, err
		}
		if _, err := d.Firmware.Campaign(c.Context(), id); err != nil {
			return rest.Response{}, refuse(err)
		}
		q := d.Infra.Store.Client(c.Context()).OTARecord.Query().
			Where(otarecord.CampaignID(id), otarecord.IDGT(page.After))
		if v := c.Query("status"); v != "" {
			if otarecord.StatusValidator(otarecord.Status(v)) != nil {
				return rest.Response{}, rest.Field("status", iam.NotAllowed)
			}
			q.Where(otarecord.StatusEQ(otarecord.Status(v)))
		}
		rows, err := q.Order(ent.Asc(otarecord.FieldID)).Limit(page.Fetch()).All(c.Context())
		if err != nil {
			return rest.Response{}, err
		}
		list, err := rest.Paginate(page, rows, func(r *ent.OTARecord) uuid.UUID { return r.ID }, upgradeView)
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(list)
	})
}

// maxUpgrades is how many records of one device are answered, the newest ones.
const maxUpgrades = 50

type deviceFirmwareBody struct {
	Version    string            `json:"version"`
	BoardType  string            `json:"board_type"`
	Components map[string]string `json:"components"`
	Upgrades   []upgradeBody     `json:"upgrades"`
	// Available is the release each component can have or is getting, and
	// Blocked why nothing is offered; see firmware.Standing.
	Available []firmwareBody `json:"available"`
	Blocked   string         `json:"blocked"`
}

func (d *Deps) deviceFirmware(ctx context.Context, id uuid.UUID) (deviceFirmwareBody, error) {
	c := d.Infra.Store.Client(ctx)
	dev, err := c.Device.Get(ctx, id)
	if ent.IsNotFound(err) {
		return deviceFirmwareBody{}, rest.E(http.StatusNotFound, deviceNotFound)
	}
	if err != nil {
		return deviceFirmwareBody{}, err
	}
	rows, err := c.OTARecord.Query().Where(otarecord.DeviceID(id)).Order(ent.Desc(otarecord.FieldRequestedAt)).
		Limit(maxUpgrades).All(ctx)
	if err != nil {
		return deviceFirmwareBody{}, err
	}
	standing, err := d.Firmware.Standing(ctx, id)
	if err != nil {
		return deviceFirmwareBody{}, err
	}
	out := deviceFirmwareBody{Version: dev.FirmwareVersion, BoardType: dev.BoardType,
		Components: dev.ComponentVersions, Upgrades: []upgradeBody{},
		Available: []firmwareBody{}, Blocked: standing.Blocked}
	for _, f := range standing.Available {
		out.Available = append(out.Available, firmwareView(f))
	}
	if out.Components == nil {
		out.Components = map[string]string{}
	}
	for _, r := range rows {
		out.Upgrades = append(out.Upgrades, upgradeView(r))
	}
	return out, nil
}

func registerDeviceFirmware(rt *Routes, d *Deps) {
	rt.Tenant(http.MethodGet, "/devices/{device_id}/firmware", iam.FirmwareRead, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("device_id", deviceNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		out, err := d.deviceFirmware(c.Context(), id)
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(out)
	})

	rt.Tenant(http.MethodPost, "/devices/{device_id}/firmware/upgrade", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("device_id", deviceNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		var in upgradeRequest
		if err := c.Decode(&in); err != nil {
			return rest.Response{}, err
		}
		return c.Idempotent(c.Account.ID.String()+"/"+id.String(), func() (rest.Response, error) {
			q := firmware.Request{Reinstall: in.Reinstall}
			if in.FirmwareID != nil {
				q.FirmwareID = uuid.MustParse(*in.FirmwareID)
			}
			var row *ent.OTARecord
			err := change(c, d, "device.firmware.upgrade", "device", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				made, err := d.Firmware.Start(ctx, id, q)
				if errors.Is(err, firmware.ErrNotFound) {
					return uuid.Nil, nil, rest.Field("firmware_id", iam.NotAllowed)
				}
				if err != nil {
					return uuid.Nil, nil, err
				}
				row = made
				return id, map[string]any{"version": made.ToVersion, "reinstall": made.Force}, nil
			})
			if err != nil {
				return rest.Response{}, err
			}
			d.poke(c.Context(), id)
			return rest.Accepted(upgradeView(row))
		})
	})

	rt.Tenant(http.MethodPost, "/devices/{device_id}/firmware/cancel", iam.FirmwareManage, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("device_id", deviceNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		err = change(c, d, "device.firmware.cancel", "device", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
			return id, nil, d.Firmware.Cancel(ctx, id)
		})
		if err != nil {
			return rest.Response{}, err
		}
		return rest.NoContent()
	})
}
