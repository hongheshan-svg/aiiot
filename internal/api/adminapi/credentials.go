package adminapi

// The accounts of a tenant with vendors. A secret goes in and never comes out:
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
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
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
var secretNames = []string{"secret", "password", "api_key", "apikey", "access_key", "access_token", "authorization"}

// hasSecretName looks for a setting called like a secret, at any depth.
func hasSecretName(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		for name, inner := range v {
			lower := strings.ToLower(name)
			if slices.ContainsFunc(secretNames, func(s string) bool { return strings.Contains(lower, s) }) ||
				hasSecretName(inner) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, hasSecretName)
	}
	return false
}

type addressSetting struct{ name, secure, plain string }

// addressSettings are the settings of the providers that name where the server
// connects, with the scheme each needs.
var addressSettings = []addressSetting{
	{"base_url", "https", "http"}, // language models
	{"endpoint", "wss", "ws"},     // speech recognition and synthesis
}

// address finds the setting of a name, matched as the providers decode it,
// without regard to case.
func address(name string) (addressSetting, bool) {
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
func checkAddresses(allowed bool, settings map[string]any) error {
	var refused []rest.FieldError
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		a, ok := address(name)
		switch {
		case !ok:
		case !allowed:
			refused = append(refused, rest.FieldError{Field: "config." + a.name, Code: setByPlatform})
		case !goodAddress(settings[name], a):
			refused = append(refused, rest.FieldError{Field: "config." + a.name, Code: iam.InvalidFormat})
		}
	}
	if len(refused) > 0 {
		return rest.Refused(refused...)
	}
	return nil
}

// goodAddress reports whether v is an absolute URL of the secure scheme, or of
// the plain one to this machine, without user info, fragment or a bare "?".
func goodAddress(v any, a addressSetting) bool {
	s, ok := v.(string)
	if !ok || strings.Contains(s, "#") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.Opaque != "" || u.Hostname() == "" || u.User != nil || u.ForceQuery {
		return false
	}
	if u.Scheme == a.plain {
		ip := net.ParseIP(u.Hostname())
		return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	}
	return u.Scheme == a.secure
}

// keepAddresses carries the stored address settings into new ones, for who may
// not send them.
func keepAddresses(settings, stored map[string]any) {
	for name, v := range stored {
		if _, ok := address(name); ok {
			settings[name] = v
		}
	}
}

// check asks whether the credential can be opened.
func check(c *Call, d *Deps, in CredentialCheck) error {
	if d.CheckCredential == nil {
		return errors.New("adminapi: no check of credentials is configured")
	}
	return d.CheckCredential(c.Context(), in)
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
	ConfigFields []string  `json:"config_fields"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func credentialView(r *ent.ProviderCredential) credentialBody {
	fields := slices.Sorted(maps.Keys(r.Config))
	return credentialBody{ID: r.ID, Kind: string(r.Kind), Provider: r.Provider, Name: r.Name, Enabled: r.Enabled,
		IsDefault: r.IsDefault, Languages: append([]string{}, r.Languages...), SecretSet: len(r.Secret) > 0,
		ConfigFields: append([]string{}, fields...), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC()}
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
func freeName(ctx context.Context, c *ent.Client, kind providercredential.Kind, name string, except uuid.UUID) error {
	taken, err := c.ProviderCredential.Query().Where(providercredential.KindEQ(kind), providercredential.Name(name),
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
func onlyDefault(ctx context.Context, c *ent.Client, kind providercredential.Kind, except uuid.UUID) error {
	return c.ProviderCredential.Update().Where(providercredential.KindEQ(kind), providercredential.IsDefault(true),
		providercredential.IDNEQ(except)).SetIsDefault(false).Exec(ctx)
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/provider-credentials", iam.CredentialRead, func(c *Call) (rest.Response, error) {
			var kind string
			err := parameters(func(f *rest.Fields) {
				kind = queryOne(c, f, "kind", string(providercredential.KindAsr), string(providercredential.KindLlm),
					string(providercredential.KindTts))
			})
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("provider-credentials", kind)
			if err != nil {
				return rest.Response{}, err
			}
			q := d.Infra.Store.Client(c.Context()).ProviderCredential.Query().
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

		rt.Tenant(http.MethodPost, "/provider-credentials", iam.CredentialManage, func(c *Call) (rest.Response, error) {
			var in newCredential
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if err := checkAddresses(mayAddress(d, c.Account.Role), in.settings); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				id, kind := store.NewID(), providercredential.Kind(*in.Kind)
				secret, settings := value(in.Secret), in.settings
				if settings == nil {
					settings = map[string]any{}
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
					if err := freeName(ctx, client, kind, *in.Name, id); err != nil {
						return err
					}
					isDefault := in.IsDefault != nil && *in.IsDefault
					if isDefault {
						if err := onlyDefault(ctx, client, kind, id); err != nil {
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

		rt.Tenant(http.MethodPatch, "/provider-credentials/{credential_id}", iam.CredentialManage, func(c *Call) (rest.Response, error) {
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
			if err := checkAddresses(mayAddress(d, c.Account.Role), in.settings); err != nil {
				return rest.Response{}, err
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
				if err := client.ProviderCredential.Update().Where(providercredential.ID(id)).
					SetUpdatedAt(time.Now().UTC().Truncate(time.Microsecond)).Exec(ctx); err != nil {
					return err
				}
				old, err := client.ProviderCredential.Query().Where(providercredential.ID(id)).Only(ctx)
				if err != nil {
					return rest.Visible(err, credentialNotFound)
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
						keepAddresses(settings, old.Config)
					}
				}
				// Switching a broken credential off must stay possible.
				if in.settings != nil || in.Secret != nil || (in.Enabled != nil && *in.Enabled) ||
					(in.IsDefault != nil && *in.IsDefault) {
					if err := check(c, d, CredentialCheck{TenantID: c.Tenant, ID: id, Kind: string(old.Kind),
						Provider: old.Provider, Config: settings, Secret: in.Secret, Sealed: old.Secret}); err != nil {
						return err
					}
				}
				u := client.ProviderCredential.UpdateOneID(id).SetNillableName(in.Name).SetNillableEnabled(in.Enabled).
					SetNillableIsDefault(in.IsDefault)
				if in.Name != nil {
					if err := freeName(ctx, client, old.Kind, *in.Name, id); err != nil {
						return err
					}
				}
				if in.IsDefault != nil && *in.IsDefault {
					if err := onlyDefault(ctx, client, old.Kind, id); err != nil {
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

		rt.Tenant(http.MethodDelete, "/provider-credentials/{credential_id}", iam.CredentialManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("credential_id", credentialNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			err = d.Infra.Store.WithTx(c.Context(), func(ctx context.Context, client *ent.Client) error {
				// Characters that named it use the tenant's default.
				if err := client.Agent.Update().Where(agent.LlmProfileID(id)).ClearLlmProfileID().Exec(ctx); err != nil {
					return err
				}
				if err := client.ProviderCredential.DeleteOneID(id).Exec(ctx); err != nil {
					return rest.Visible(err, credentialNotFound)
				}
				return d.IAM.Audit(ctx, event(c, "credential.delete", "provider_credential", id, nil))
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
