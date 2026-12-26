package adminapi

// The set-ups of outside services: a tenant's own, and the platform's default
// ones, which have no tenant. A secret goes in and never comes out:
// no response, audit entry, log line or error has it. The settings beside it
// are not served either, only their names, since what is typed there by
// mistake may be a secret too.

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"maps"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	"github.com/hongheshan-svg/aiiot/internal/voiceclone"
)

const (
	credentialNotFound = "credential.not_found"
	maxSecret          = 4096
	maxSettings        = 8 << 10
	maxLanguages       = 20
	// setByPlatform refuses a field that only the platform sets.
	setByPlatform = "set_by_platform"
)

var providerRE = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

// secretNames are what a setting may not be called: such a value belongs in
// the secret, which is sealed.
var secretNames = []string{"secret", "password", "apikey", "accesskey", "accesstoken", "privatekey", "authorization", "cookie"}

// secretName compares without case, "-" and "_". A name ending in "token" is a
// secret; "max_tokens" and the like, which count them, are not.
func secretName(name string) bool {
	n := strings.NewReplacer("-", "", "_", "").Replace(strings.ToLower(name))
	return strings.HasSuffix(n, "token") || slices.ContainsFunc(secretNames, func(s string) bool { return strings.Contains(n, s) })
}

// hasSecretName looks for a setting called like a secret, at any depth.
func hasSecretName(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		for name, inner := range v {
			if secretName(name) || hasSecretName(inner) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, hasSecretName)
	}
	return false
}

type addressSetting struct {
	name, secure, plain string
	plainPrivate        bool // of the platform's own set-up
}

// addressSettings are the settings that name where the server connects, with
// the scheme each needs, for providers that do not describe themselves.
var addressSettings = []addressSetting{
	{name: "base_url", secure: "https", plain: "http"}, // language models
	{name: "endpoint", secure: "wss", plain: "ws"},     // speech recognition and synthesis
}

// address finds the setting of a name, matched as the providers decode it,
// without regard to case: one that the provider's description says is an
// address, or one of the usual names. A host has no schemes.
func address(kind, provider, name string) (addressSetting, bool) {
	if d, ok := service.Lookup(service.Kind(kind), provider); ok {
		for _, f := range d.Fields {
			if f.Address() && strings.EqualFold(name, f.ID) {
				a := addressSetting{name: f.ID}
				if len(f.Schemes) == 2 {
					a.secure, a.plain, a.plainPrivate = f.Schemes[0], f.Schemes[1], f.PlainPrivate
				}
				return a, true
			}
		}
	}
	i := slices.IndexFunc(addressSettings, func(a addressSetting) bool { return strings.EqualFold(name, a.name) })
	if i < 0 {
		return addressSetting{}, false
	}
	return addressSettings[i], true
}

// mayAddress reports whether an account may set where the server connects. A
// platform administrator always may. A tenant may while the server refuses to
// dial addresses that are not public; otherwise it could aim the server's
// requests at the network it runs in.
func mayAddress(d *Deps, role iam.Role) bool {
	return role == iam.PlatformAdmin || d.PublicAddressesOnly
}

// checkAddresses refuses address settings from an account that may not set
// them, and addresses that are not fit for one.
func checkAddresses(allowed, platform bool, kind, provider string, settings map[string]any) error {
	var refused []rest.FieldError
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		a, ok := address(kind, provider, name)
		switch {
		case !ok:
		case !allowed:
			refused = append(refused, rest.FieldError{Field: "config." + a.name, Code: setByPlatform})
		case !goodAddress(settings[name], a, platform):
			refused = append(refused, rest.FieldError{Field: "config." + a.name, Code: iam.InvalidFormat})
		}
	}
	if len(refused) > 0 {
		return rest.Refused(refused...)
	}
	return nil
}

var hostRE = regexp.MustCompile(`^[A-Za-z0-9._-]{1,253}$`)

// goodAddress reports whether v is an absolute URL of the secure scheme, or of
// the plain one to this machine, without user info, fragment or a bare "?"; for
// a host, a host name or an IP address. Where the provider allows it, the plain
// one of the platform's own set-up may also name a private address, or a host:
// that it resolves to one is for the guard of the connection to see.
func goodAddress(v any, a addressSetting, platform bool) bool {
	s, ok := v.(string)
	if !ok || strings.Contains(s, "#") {
		return false
	}
	if a.secure == "" {
		return hostRE.MatchString(s) || net.ParseIP(s) != nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Opaque != "" || u.Hostname() == "" || u.User != nil || u.ForceQuery {
		return false
	}
	if u.Scheme == a.plain {
		ip := net.ParseIP(u.Hostname())
		if platform && a.plainPrivate {
			return ip == nil || ip.IsLoopback() || ip.IsPrivate()
		}
		return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	}
	return u.Scheme == a.secure
}

// keepAddresses carries the stored address settings into new ones, for who may
// not send them.
func keepAddresses(kind, provider string, settings, stored map[string]any) {
	for name, v := range stored {
		if _, ok := address(kind, provider, name); ok {
			settings[name] = v
		}
	}
}

// checkForm refuses what the description of the provider rules out, naming the
// field; tenant says that the set-up is a tenant's own, of which some ask more.
// What it does not know is left to whoever opens the provider.
func checkForm(kind, provider string, settings map[string]any, secretSet, tenant bool) error {
	d, ok := service.Lookup(service.Kind(kind), provider)
	if !ok {
		return nil
	}
	var refused []rest.FieldError
	refuse := func(field, code string) { refused = append(refused, rest.FieldError{Field: field, Code: code}) }
	for _, f := range d.Fields {
		if f.Secret {
			if (f.Required || tenant && f.RequiredOfTenants) && !secretSet {
				refuse("secret", iam.Required)
			}
			continue
		}
		v, set := settings[f.ID]
		must := f.Required || tenant && f.RequiredOfTenants
		if tenant && slices.ContainsFunc(f.Choices, func(o service.Option) bool { return o.PlatformOnly && v == o.Value }) {
			refuse("config."+f.ID, iam.NotAllowed)
			continue
		}
		if tenant && f.RequiredOfTenants && set && v == "" {
			refuse("config."+f.ID, iam.Required)
			continue
		}
		if !set {
			// A setting that only the platform sets may be missing here and
			// still be kept.
			if must {
				refuse("config."+f.ID, iam.Required)
			}
			continue
		}
		good := true
		switch f.Type {
		case service.String, service.URL, service.Host:
			s, is := v.(string)
			good = is && (!f.Required || s != "")
		case service.Integer:
			n, is := v.(float64)
			good = is && n == math.Trunc(n)
		case service.Number:
			_, good = v.(float64)
		case service.Boolean:
			_, good = v.(bool)
		case service.Object:
			_, good = v.(map[string]any)
		case service.Choice:
			good = slices.ContainsFunc(f.Choices, func(o service.Option) bool { return v == o.Value })
		}
		if !good {
			refuse("config."+f.ID, iam.InvalidFormat)
		}
	}
	if len(refused) > 0 {
		return rest.Refused(refused...)
	}
	return nil
}

// check asks whether the credential can be opened.
func check(c *Call, d *Deps, in CredentialCheck) error {
	if d.CheckCredential == nil {
		return errors.New("adminapi: no check of credentials is configured")
	}
	return d.CheckCredential(c.Context(), in)
}

// credentialStatus is what the last connection test of the stored values found.
type credentialStatus struct {
	// State is untested, ok or failing.
	State    string     `json:"state"`
	TestedAt *time.Time `json:"tested_at,omitempty"`
	OKSince  *time.Time `json:"ok_since,omitempty"`
	Reason   string     `json:"reason,omitempty"`
}

func statusOf(r *ent.ProviderCredential) credentialStatus {
	s := credentialStatus{State: "untested", TestedAt: utc(r.TestedAt), OKSince: utc(r.OkSince), Reason: r.TestReason}
	switch {
	case r.TestedAt == nil:
	case r.TestReason == "":
		s.State = "ok"
	default:
		s.State = "failing"
	}
	return s
}

type credentialBody struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Provider  string    `json:"provider"`
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	IsDefault bool      `json:"is_default"`
	Languages []string  `json:"languages"`
	SecretSet bool      `json:"secret_set"`
	// ConfigFields names the settings that are set.
	ConfigFields []string         `json:"config_fields"`
	Status       credentialStatus `json:"status"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
}

func credentialView(r *ent.ProviderCredential) credentialBody {
	fields := slices.Sorted(maps.Keys(r.Config))
	return credentialBody{ID: r.ID, Kind: string(r.Kind), Provider: r.Provider, Name: r.Name, Enabled: r.Enabled,
		IsDefault: r.IsDefault, Languages: append([]string{}, r.Languages...), SecretSet: len(r.Secret) > 0,
		ConfigFields: append([]string{}, fields...), Status: statusOf(r), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
}

type credentialFields struct {
	Name      *string        `json:"name"`
	Config    jsontext.Value `json:"config"`
	Secret    *string        `json:"secret"`
	Enabled   *bool          `json:"enabled"`
	IsDefault *bool          `json:"is_default"`
	Languages *[]string      `json:"languages"`

	settings map[string]any
}

func (b *credentialFields) check(f *rest.Fields) {
	if b.Name != nil {
		checkName(f, "name", *b.Name, 1)
	}
	if b.Secret != nil && len(*b.Secret) > maxSecret {
		f.Add("secret", iam.TooLong)
	}
	if raw := object(f, "config", b.Config); raw != nil {
		switch {
		case len(raw) > maxSettings:
			f.Add("config", iam.TooLong)
		case json.Unmarshal(raw, &b.settings) != nil:
			f.Add("config", iam.InvalidFormat)
		case hasSecretName(b.settings):
			f.Add("config", iam.NotAllowed)
		}
	}
	if b.Languages != nil {
		list := *b.Languages
		if len(list) > maxLanguages {
			f.Add("languages", iam.TooLong)
			return
		}
		for i, tag := range list {
			if tag == "" || core.ParseLanguage(tag) != tag || slices.Contains(list[:i], tag) {
				f.Add("languages", iam.InvalidFormat)
				return
			}
		}
	}
}

type newCredential struct {
	Kind     *string `json:"kind"`
	Provider *string `json:"provider"`
	credentialFields
}

func (b *newCredential) Validate(f *rest.Fields) {
	if f.Required("kind", b.Kind) && providercredential.KindValidator(providercredential.Kind(*b.Kind)) != nil {
		f.Add("kind", iam.NotAllowed)
	}
	if f.Required("provider", b.Provider) && (len(*b.Provider) > 32 || !providerRE.MatchString(*b.Provider)) {
		f.Add("provider", iam.InvalidFormat)
	}
	f.Required("name", b.Name)
	b.check(f)
}

type credentialUpdate struct{ credentialFields }

func (b *credentialUpdate) Validate(f *rest.Fields) { b.check(f) }

// level restricts a statement to the platform's rows, or, for a tenant, leaves
// the restriction to the context. Under the bypass of a platform operation a
// statement without it would reach the rows of every tenant.
func level(platform bool) predicate.ProviderCredential {
	if platform {
		return providercredential.TenantIDIsNil()
	}
	return providercredential.TenantIDNotNil()
}

// writeCredential makes a change that may take the default of its kind, or a
// name, away from another one. It repeats it when a change made at the same
// time took the default first.
func writeCredential(c *Call, d *Deps, do func(context.Context, *ent.Client) error) error {
	var err error
	for range attempts {
		err = d.Infra.Store.WithTx(c.Context(), do)
		if !store.IsDuplicate(err) {
			return err
		}
	}
	return err
}

// freeName refuses a name that another credential of the kind has.
func freeName(ctx context.Context, c *ent.Client, platform bool, kind providercredential.Kind, name string, except uuid.UUID) error {
	taken, err := c.ProviderCredential.Query().Where(level(platform), providercredential.KindEQ(kind), providercredential.Name(name),
		providercredential.IDNEQ(except)).Exist(ctx)
	if err == nil && taken {
		err = rest.E(http.StatusConflict, "credential.name_taken")
	}
	return err
}

// seal is the secret as it is stored.
func seal(d *Deps, tenant, id uuid.UUID, secret string) ([]byte, error) {
	if secret == "" {
		return nil, nil
	}
	if d.SealSecret == nil {
		return nil, errors.New("adminapi: no sealer of credentials is configured")
	}
	sealed, err := d.SealSecret(tenant, id, secret)
	if err != nil {
		return nil, fmt.Errorf("adminapi: seal a secret: %w", err)
	}
	return sealed, nil
}

// onlyDefault takes the default of a kind from every other credential.
func onlyDefault(ctx context.Context, c *ent.Client, platform bool, kind providercredential.Kind, except uuid.UUID) error {
	return c.ProviderCredential.Update().Where(level(platform), providercredential.KindEQ(kind), providercredential.IsDefault(true),
		providercredential.IDNEQ(except)).SetIsDefault(false).Exec(ctx)
}

// credentialRoutes adds the operations on the set-ups of one level: under
// prefix "" a tenant's own, under "/platform" the platform's.
func credentialRoutes(rt *Routes, d *Deps, platform bool) {
	prefix, read, manage := "", iam.CredentialRead, iam.CredentialManage
	add := rt.Tenant
	if platform {
		prefix, read, manage = "/platform", iam.PlatformServiceManage, iam.PlatformServiceManage
		add = rt.Platform
	}
	add(http.MethodGet, prefix+"/provider-credentials", read, func(c *Call) (rest.Response, error) {
		var kind string
		err := parameters(func(f *rest.Fields) {
			var kinds []string
			for _, k := range service.Kinds() {
				kinds = append(kinds, string(k))
			}
			kind = queryOne(c, f, "kind", kinds...)
		})
		if err != nil {
			return rest.Response{}, err
		}
		page, err := c.Page(prefix+"provider-credentials", kind)
		if err != nil {
			return rest.Response{}, err
		}
		q := d.Infra.Store.Client(c.Context()).ProviderCredential.Query().Where(level(platform)).
			Order(providercredential.ByID()).Limit(page.Fetch())
		if page.After != uuid.Nil {
			q.Where(providercredential.IDGT(page.After))
		}
		if kind != "" {
			q.Where(providercredential.KindEQ(providercredential.Kind(kind)))
		}
		rows, err := q.All(c.Context())
		if err != nil {
			return rest.Response{}, err
		}
		list, err := rest.Paginate(page, rows, func(r *ent.ProviderCredential) uuid.UUID { return r.ID }, credentialView)
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(list)
	})

	add(http.MethodPost, prefix+"/provider-credentials", manage, func(c *Call) (rest.Response, error) {
		var in newCredential
		if err := c.Decode(&in); err != nil {
			return rest.Response{}, err
		}
		if err := checkAddresses(mayAddress(d, c.Account.Role), platform, *in.Kind, *in.Provider, in.settings); err != nil {
			return rest.Response{}, err
		}
		return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
			id, kind := store.NewID(), providercredential.Kind(*in.Kind)
			secret, settings := value(in.Secret), in.settings
			if settings == nil {
				settings = map[string]any{}
			}
			if err := checkForm(*in.Kind, *in.Provider, settings, secret != "", !platform); err != nil {
				return rest.Response{}, err
			}
			if err := check(c, d, CredentialCheck{TenantID: c.Tenant, ID: id, Kind: *in.Kind,
				Provider: *in.Provider, Config: settings, Secret: &secret}); err != nil {
				return rest.Response{}, err
			}
			sealed, err := seal(d, c.Tenant, id, value(in.Secret))
			if err != nil {
				return rest.Response{}, err
			}
			var row *ent.ProviderCredential
			err = writeCredential(c, d, func(ctx context.Context, client *ent.Client) error {
				if err := freeName(ctx, client, platform, kind, *in.Name, id); err != nil {
					return err
				}
				isDefault := in.IsDefault != nil && *in.IsDefault
				if isDefault {
					if err := onlyDefault(ctx, client, platform, kind, id); err != nil {
						return err
					}
				}
				create := client.ProviderCredential.Create().SetID(id).SetKind(kind).SetProvider(*in.Provider).
					SetName(*in.Name).SetIsDefault(isDefault).SetNillableEnabled(in.Enabled)
				if in.settings != nil {
					create.SetConfig(in.settings)
				}
				if sealed != nil {
					create.SetSecret(sealed)
				}
				if in.Languages != nil {
					create.SetLanguages(*in.Languages)
				}
				if row, err = create.Save(ctx); err != nil {
					return err
				}
				return d.IAM.Audit(ctx, event(c, "credential.create", "provider_credential", id,
					map[string]any{"kind": *in.Kind, "provider": *in.Provider, "changed": c.Members()}))
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.Created(credentialView(row))
		})
	})

	add(http.MethodPatch, prefix+"/provider-credentials/{credential_id}", manage, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("credential_id", credentialNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		var in credentialUpdate
		if err := c.Decode(&in); err != nil {
			return rest.Response{}, err
		}
		if c.EmptyObject() {
			return rest.Response{}, rest.Field("body", iam.Required)
		}
		var sealed []byte
		if in.Secret != nil {
			if sealed, err = seal(d, c.Tenant, id, *in.Secret); err != nil {
				return rest.Response{}, err
			}
		}
		var row *ent.ProviderCredential
		err = writeCredential(c, d, func(ctx context.Context, client *ent.Client) error {
			// The write first makes changes of one credential take turns, so
			// that a secret stored meanwhile is seen below.
			if err := client.ProviderCredential.Update().Where(level(platform), providercredential.ID(id)).
				SetUpdatedAt(time.Now().UTC().Truncate(time.Microsecond)).Exec(ctx); err != nil {
				return err
			}
			old, err := client.ProviderCredential.Query().Where(level(platform), providercredential.ID(id)).Only(ctx)
			if err != nil {
				return rest.Visible(err, credentialNotFound)
			}
			if err := checkAddresses(mayAddress(d, c.Account.Role), platform, string(old.Kind), old.Provider, in.settings); err != nil {
				return err
			}
			// The settings say where the secret is sent, so whoever changes
			// them must know it.
			if in.settings != nil && in.Secret == nil && len(old.Secret) > 0 {
				return rest.Field("secret", iam.Required)
			}
			settings := old.Config
			if in.settings != nil {
				// A clone, as the change may be tried again.
				settings = maps.Clone(in.settings)
				if !mayAddress(d, c.Account.Role) {
					keepAddresses(string(old.Kind), old.Provider, settings, old.Config)
				}
			}
			// Switching a broken credential off must stay possible.
			if in.settings != nil || in.Secret != nil || (in.Enabled != nil && *in.Enabled) ||
				(in.IsDefault != nil && *in.IsDefault) {
				secretSet := len(old.Secret) > 0
				if in.Secret != nil {
					secretSet = *in.Secret != ""
				}
				if err := checkForm(string(old.Kind), old.Provider, settings, secretSet, !platform); err != nil {
					return err
				}
				if err := check(c, d, CredentialCheck{TenantID: c.Tenant, ID: id, Kind: string(old.Kind),
					Provider: old.Provider, Config: settings, Secret: in.Secret, Sealed: old.Secret}); err != nil {
					return err
				}
			}
			u := client.ProviderCredential.UpdateOneID(id).Where(level(platform)).SetNillableName(in.Name).SetNillableEnabled(in.Enabled).
				SetNillableIsDefault(in.IsDefault)
			if in.Name != nil {
				if err := freeName(ctx, client, platform, old.Kind, *in.Name, id); err != nil {
					return err
				}
			}
			if in.IsDefault != nil && *in.IsDefault {
				if err := onlyDefault(ctx, client, platform, old.Kind, id); err != nil {
					return err
				}
			}
			if in.settings != nil {
				u.SetConfig(settings)
			}
			switch {
			case sealed != nil:
				u.SetSecret(sealed)
			case in.Secret != nil:
				u.ClearSecret()
			}
			if in.Languages != nil {
				u.SetLanguages(*in.Languages)
			}
			// Other values have not been tested.
			if in.settings != nil || in.Secret != nil {
				u.ClearTestedAt().SetTestReason("").ClearOkSince()
			}
			if row, err = u.Save(ctx); err != nil {
				return rest.Visible(err, credentialNotFound)
			}
			return d.IAM.Audit(ctx, event(c, "credential.update", "provider_credential", id,
				map[string]any{"changed": c.Members()}))
		})
		if err != nil {
			return rest.Response{}, err
		}
		return rest.OK(credentialView(row))
	})

	add(http.MethodDelete, prefix+"/provider-credentials/{credential_id}", manage, func(c *Call) (rest.Response, error) {
		id, err := c.PathID("credential_id", credentialNotFound)
		if err != nil {
			return rest.Response{}, err
		}
		// While the account can still be reached, the voices in its speaker
		// slots are overwritten.
		old, err := d.Infra.Store.Client(c.Context()).ProviderCredential.Query().
			Where(level(platform), providercredential.ID(id)).Only(c.Context())
		if err != nil {
			return rest.Response{}, rest.Visible(err, credentialNotFound)
		}
		if v := clonerOf(c, d, old); v != nil {
			// What fails leaves slots that are never used again.
			_ = voiceclone.Overwrite(c.Context(), d.Infra.Store, v, id)
		}
		err = d.Infra.Store.WithTx(c.Context(), func(ctx context.Context, client *ent.Client) error {
			// Characters that named it use the tenant's default.
			// No character can name one of the platform.
			if !platform {
				if err := client.Agent.Update().Where(agent.LlmProfileID(id)).ClearLlmProfileID().Exec(ctx); err != nil {
					return err
				}
			}
			if err := client.ProviderCredential.DeleteOneID(id).Where(level(platform)).Exec(ctx); err != nil {
				return rest.Visible(err, credentialNotFound)
			}
			// Its speaker slots go with it, those that hold a voice once the
			// voice has.
			if err := voiceclone.SetSlots(ctx, d.Infra.Store, c.Tenant, id, nil); err != nil {
				return err
			}
			return d.IAM.Audit(ctx, event(c, "credential.delete", "provider_credential", id, nil))
		})
		if err != nil {
			return rest.Response{}, err
		}
		return rest.NoContent()
	})
}

func init() {
	register(func(rt *Routes, d *Deps) {
		credentialRoutes(rt, d, false)
		credentialRoutes(rt, d, true)
	})
}
