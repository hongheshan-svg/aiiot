package main

// Commands that create what devices need: tenant, product, character,
// voice and vendor credentials.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/api/adminapi"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/asr"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/credential"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/llm"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/provider"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/speaker"
	"github.com/hongheshan-svg/aiiot/internal/capability/voice/tts"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/driver"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/push"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entagent "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/agent"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/providercredential"
	entvoice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voice"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/voiceproductsetting"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

type tenantSpec struct {
	name, slug, brand, appKey, timezone, locale string
}

func (t *tenantSpec) flags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&t.brand, "brand", "", "brand name (default: the tenant's name)")
	f.StringVar(&t.appKey, "app-key", "", "key of the brand's app, unique across tenants (default: the slug)")
	f.StringVar(&t.timezone, "timezone", "", "IANA time zone of the tenant (default Asia/Shanghai)")
	f.StringVar(&t.locale, "locale", "", "default language of the tenant and brand (default zh-CN)")
}

// create makes the tenant and its brand in one transaction.
func (t tenantSpec) create(ctx context.Context, s *store.Store) (tenantID, brandID uuid.UUID, err error) {
	tenantID, brandID, err = iam.CreateTenant(ctx, s, iam.TenantSpec{Name: t.name, Slug: t.slug,
		Brand: t.brand, AppKey: t.appKey, Timezone: t.timezone, Locale: t.locale})
	return tenantID, brandID, friendly("create the tenant", err)
}

type productSpec struct {
	name, key, category, agent string
	isDefault, requireProof    bool
	allowPlaintextControl      bool
	// Empty and nil take the category's defaults.
	protocol, provisioning string
	capabilities           []string
	// model, if set, replaces the category's thing model.
	model json.RawMessage
}

func (p productSpec) create(ctx context.Context, s *store.Store) (*ent.Product, error) {
	spec := product.Spec{Name: p.name, Key: p.key, Category: p.category, Protocol: p.protocol,
		Provisioning: p.provisioning, Capabilities: p.capabilities, ThingModel: p.model}
	if err := (product.Checker{Store: s}).Resolve(ctx, &spec); err != nil {
		if e, ok := errors.AsType[*product.Invalid](err); ok {
			switch {
			case e.Field == "protocol" && e.Reason == product.Required:
				return nil, fmt.Errorf("%w: give --protocol", err)
			case e.Field == "provisioning" || e.Field == "key":
				return nil, fmt.Errorf("--%s: %w", e.Field, err)
			}
		}
		return nil, err
	}
	p.key, p.protocol, p.provisioning, p.capabilities = spec.Key, spec.Protocol, spec.Provisioning, spec.Capabilities
	agent, err := parseID("agent", p.agent)
	if err != nil {
		return nil, err
	}
	var out *ent.Product
	err = s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if agent != nil {
			if err := offered(ctx, c, *agent); err != nil {
				return err
			}
		}
		if p.isDefault {
			if err := c.Product.Update().Where(entproduct.IsDefault(true)).SetIsDefault(false).Exec(ctx); err != nil {
				return err
			}
		}
		create := c.Product.Create().SetKey(p.key).SetName(p.name).SetCategory(p.category).
			SetProtocol(p.protocol).SetCapabilities(p.capabilities).SetProvisioning(p.provisioning).
			SetIsDefault(p.isDefault).SetRequireProof(p.requireProof).SetAllowPlaintextControl(p.allowPlaintextControl)
		if spec.ThingModel != nil {
			create.SetThingModel(spec.ThingModel)
		}
		if out, err = create.Save(ctx); err != nil || agent == nil {
			return err
		}
		return setDefaultAgent(ctx, c, out.ID, *agent)
	})
	return out, friendly("create the product", err)
}

// offered checks that a product may default to the agent: a private one of an
// app user would be shown to everybody.
func offered(ctx context.Context, c *ent.Client, id uuid.UUID) error {
	ok, err := c.Agent.Query().Where(entagent.ID(id), entagent.IsTemplate(true)).Exist(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("there is no character %s of this tenant's own", id)
	}
	return nil
}

// setDefaultAgent sets the character of the product's devices that have none of
// their own.
func setDefaultAgent(ctx context.Context, c *ent.Client, productID, agentID uuid.UUID) error {
	n, err := c.VoiceProductSetting.Update().Where(voiceproductsetting.ProductID(productID)).
		SetDefaultAgentID(agentID).Save(ctx)
	if err != nil || n > 0 {
		return err
	}
	return c.VoiceProductSetting.Create().SetProductID(productID).SetDefaultAgentID(agentID).Exec(ctx)
}

// protocolConfig is the flags of a protocol_config. --config is taken: it names
// the server's configuration file.
type protocolConfig struct{ inline, file string }

func (j *protocolConfig) flags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&j.inline, "protocol-config", "", "configuration for the protocol adapter, a JSON object")
	cmd.Flags().StringVar(&j.file, "protocol-config-file", "", "file with that configuration")
}

// read returns nil when neither flag is given.
func (j protocolConfig) read() (json.RawMessage, error) {
	raw := []byte(j.inline)
	if j.file != "" {
		if j.inline != "" {
			return nil, errors.New("give --protocol-config or --protocol-config-file, not both")
		}
		var err error
		if raw, err = os.ReadFile(j.file); err != nil {
			return nil, err
		}
	} else if j.inline == "" {
		return nil, nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, errors.New("the protocol configuration must be a JSON object")
	}
	return raw, nil
}

type agentSpec struct {
	name, persona, greeting, language, voice, llm string
	// quietOnWake is the opposite of Agent.wake_reply, so that the zero value
	// keeps the default.
	quietOnWake bool
}

func (a agentSpec) create(ctx context.Context, s *store.Store) (uuid.UUID, error) {
	voiceID, err := parseID("voice", a.voice)
	if err != nil {
		return uuid.Nil, err
	}
	llmID, err := parseID("llm", a.llm)
	if err != nil {
		return uuid.Nil, err
	}
	if llmID != nil {
		ok, err := s.Client(ctx).ProviderCredential.Query().
			Where(providercredential.ID(*llmID), providercredential.KindEQ(providercredential.KindLlm)).Exist(ctx)
		if err != nil {
			return uuid.Nil, friendly("create the character", err)
		}
		if !ok {
			return uuid.Nil, fmt.Errorf("--llm: there is no model credential %s", llmID)
		}
	}
	id := store.NewID()
	err = s.Client(ctx).Agent.Create().SetID(id).SetIsTemplate(true).SetName(a.name).SetPersonaPrompt(a.persona).
		SetGreeting(a.greeting).SetWakeReply(!a.quietOnWake).SetLanguage(a.language).SetNillableVoiceID(voiceID).SetNillableLlmProfileID(llmID).Exec(ctx)
	return id, friendly("create the character", err)
}

type voiceSpec struct {
	provider, voiceID, name, language, gender string
}

func (v voiceSpec) create(ctx context.Context, s *store.Store) (uuid.UUID, error) {
	id := store.NewID()
	create := s.Client(ctx).Voice.Create().SetID(id).SetProvider(v.provider).SetProviderVoiceID(v.voiceID).SetName(v.name)
	if v.language == "" || core.ParseLanguage(v.language) != v.language {
		return uuid.Nil, fmt.Errorf("--language: %q is not a canonical language tag such as en-US", v.language)
	}
	create.SetLanguage(v.language)
	if v.gender != "" {
		create.SetGender(entvoice.Gender(v.gender))
	}
	return id, friendly("create the voice", create.Exec(ctx))
}

type credentialSpec struct {
	kind, provider, name string
	languages            []string
	isDefault            bool
	settings             map[string]any // nil keeps what is stored
	secret               string         // empty keeps what is stored
}

// checkCredential opens the provider, which validates settings and secret
// without calling the vendor.
// platform says that the set-up is the platform's own.
func checkCredential(ctx context.Context, env driver.Env, kind, name string, settings map[string]any, secret string,
	platform bool,
) error {
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	cfg := provider.Config{Settings: raw, Secret: secret, Platform: platform}
	switch kind {
	case "asr":
		_, err = asr.Open(ctx, name, cfg, env)
	case "llm", "vision":
		_, err = llm.Open(ctx, name, cfg, env)
	case "tts":
		_, err = tts.Open(ctx, name, cfg, env)
	case "speaker":
		_, err = speaker.Open(ctx, name, cfg, env)
	case "sms":
		_, err = notify.OpenSMS(ctx, name, notify.Config{Settings: cfg.Settings, Secret: cfg.Secret}, env)
	case "email":
		_, err = notify.OpenMail(ctx, name, notify.Config{Settings: cfg.Settings, Secret: cfg.Secret}, env)
	case "push":
		_, err = push.Open(ctx, name, push.Config{Settings: cfg.Settings, Secret: cfg.Secret}, env)
	default:
		return fmt.Errorf("--kind must be asr, llm or tts, not %q", kind)
	}
	return err
}

// standInSecret is a secret that any provider could take, to tell what is wrong.
const standInSecret = "stand-in-secret"

// credentialCheck is checkCredential for the console, which gets the field to
// blame. The messages of the providers are dropped: they may quote what was
// typed, and a secret may have been typed in the wrong place.
func credentialCheck(sealer *crypto.Sealer, env driver.Env) func(context.Context, adminapi.CredentialCheck) error {
	return func(ctx context.Context, in adminapi.CredentialCheck) error {
		var secret string
		if in.Secret != nil {
			secret = *in.Secret
		} else if len(in.Sealed) > 0 {
			var err error
			if secret, err = credential.OpenFor(sealer, in.TenantID, in.ID, in.Sealed); err != nil {
				return err
			}
		}
		platform := in.TenantID == uuid.Nil
		err := checkCredential(ctx, env, in.Kind, in.Provider, in.Config, secret, platform)
		switch {
		case err == nil:
			return nil
		case strings.Contains(err.Error(), "unknown driver "):
			return &iam.Invalid{Field: "provider", Reason: iam.NotAllowed}
		case checkCredential(ctx, env, in.Kind, in.Provider, in.Config, standInSecret, platform) != nil:
			return &iam.Invalid{Field: "config", Reason: iam.InvalidFormat}
		case secret == "":
			return &iam.Invalid{Field: "secret", Reason: iam.Required}
		}
		return &iam.Invalid{Field: "secret", Reason: iam.InvalidFormat}
	}
}

// set creates the credential of that kind and name, or updates it.
func (p credentialSpec) set(ctx context.Context, s *store.Store, sealer *crypto.Sealer) (uuid.UUID, error) {
	for _, l := range p.languages {
		if core.ParseLanguage(l) != l {
			return uuid.Nil, fmt.Errorf("--language: %q is not a canonical language tag such as zh-CN", l)
		}
	}
	tenantID, ok := tenancy.Tenant(ctx)
	if !ok {
		return uuid.Nil, errors.New("no tenant")
	}
	kind := providercredential.Kind(p.kind)
	old, err := s.Client(ctx).ProviderCredential.Query().
		Where(providercredential.KindEQ(kind), providercredential.Name(p.name)).Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return uuid.Nil, friendly("set the credential", err)
	}
	id, settings, secret := store.NewID(), p.settings, p.secret
	if old != nil {
		id = old.ID
		if settings == nil {
			settings = old.Config
		}
		// A secret belongs to the vendor it was given for.
		if secret == "" && p.provider == old.Provider {
			if secret, err = credential.Open(sealer, tenantID, id, old.Secret); err != nil {
				return uuid.Nil, err
			}
		}
	}
	if settings == nil {
		settings = map[string]any{}
	}
	// Opening only validates and writes nothing; the development senders still
	// want a directory named.
	if err := checkCredential(ctx, driver.Env{DataDir: os.TempDir()}, p.kind, p.provider, settings, secret, false); err != nil {
		return uuid.Nil, err
	}
	sealed, err := credential.Seal(sealer, tenantID, id, secret)
	if err != nil {
		return uuid.Nil, err
	}
	err = s.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if p.isDefault {
			err := c.ProviderCredential.Update().
				Where(providercredential.KindEQ(kind), providercredential.IsDefault(true), providercredential.IDNEQ(id)).
				SetIsDefault(false).Exec(ctx)
			if err != nil {
				return err
			}
		}
		if old == nil {
			create := c.ProviderCredential.Create().SetID(id).SetKind(kind).SetProvider(p.provider).SetName(p.name).
				SetConfig(settings).SetIsDefault(p.isDefault).SetLanguages(append([]string{}, p.languages...))
			if sealed != nil {
				create.SetSecret(sealed)
			}
			return create.Exec(ctx)
		}
		u := c.ProviderCredential.UpdateOneID(id).SetProvider(p.provider).SetConfig(settings).
			SetIsDefault(p.isDefault).SetEnabled(true).ClearTestedAt().SetTestReason("").ClearOkSince()
		if p.languages != nil {
			u.SetLanguages(p.languages)
		}
		if sealed != nil {
			u.SetSecret(sealed)
		} else {
			u.ClearSecret()
		}
		return u.Exec(ctx)
	})
	return id, friendly("set the credential", err)
}

// demoVendors are what the demo build sets up so that a conversation works
// without any account. Nil in other builds.
type demoVendors struct {
	voiceProvider, voiceID string
	credentials            []credentialSpec
}

var demo *demoVendors

// defaultDoubaoVoice is a voice of synthesis model 2.0 named in the vendor's
// documents.
const defaultDoubaoVoice = "zh_female_vv_uranus_bigtts"

func newTenantCmd() *cobra.Command {
	o := &operator{}
	var t tenantSpec
	create := o.command("create", "Create a tenant with its brand; prints the tenant id", cobra.NoArgs, true,
		func(ctx context.Context, _ []string) error {
			id, brand, err := t.create(ctx, o.store)
			if err != nil {
				return err
			}
			return o.print(id.String(), map[string]any{"tenant_id": id, "brand_id": brand, "slug": t.slug})
		})
	create.Flags().StringVar(&t.name, "name", "", "name of the tenant")
	create.Flags().StringVar(&t.slug, "slug", "", "short lower-case name, unique")
	t.flags(create)
	mustSet(create, "name", "slug")
	return group("tenant", "Manage tenants", create)
}

func mustSet(cmd *cobra.Command, flags ...string) {
	for _, f := range flags {
		if err := cmd.MarkFlagRequired(f); err != nil {
			panic(err) // a flag that does not exist
		}
	}
}

func group(use, short string, commands ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{Use: use, Short: short}
	cmd.AddCommand(commands...)
	return cmd
}

func newProductCmd() *cobra.Command {
	o := &operator{}
	p := productSpec{}
	var createModel, setModel thingModelFlag
	create := o.tenantCommand("create", "Create a product; prints its product key", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			var err error
			if p.model, err = createModel.read(); err != nil {
				return err
			}
			created, err := p.create(ctx, o.store)
			if err != nil {
				return err
			}
			return o.printProduct(ctx, created)
		})
	f := create.Flags()
	f.StringVar(&p.name, "name", "", "name of the product")
	f.StringVar(&p.key, "key", "", "product key, part of the check-in address (default: random)")
	f.StringVar(&p.category, "category", "ai_toy", "kind of product: "+strings.Join(category.Names(), ", "))
	f.StringVar(&p.protocol, "protocol", "", "protocol adapter (default: the category's)")
	f.StringSliceVar(&p.capabilities, "capability", nil, "capabilities of its devices (default: the category's)")
	f.StringVar(&p.provisioning, "provisioning", "",
		"how devices come into being: activation_code or preregistered (default: the category's)")
	f.StringVar(&p.agent, "agent", "", "id of the default character")
	f.BoolVar(&p.isDefault, "default", false, "take devices that call the tenant's domain without a product key")
	f.BoolVar(&p.requireProof, "require-proof", false, "activate only devices that prove to hold the key of their serial number")
	f.BoolVar(&p.allowPlaintextControl, "allow-plaintext-control", false, plaintextControlUsage)
	createModel.flags(create)
	mustSet(create, "name")

	so := &operator{}
	var agent string
	var isDefault, requireProof, allowPlaintext, categoryDefaults bool
	var added product.Added
	var set *cobra.Command
	var config protocolConfig
	set = so.tenantCommand("set <product-key>", "Change a product's default character, protocol configuration or switches",
		cobra.ExactArgs(1), func(ctx context.Context, args []string) error {
			agentID, err := parseID("agent", agent)
			if err != nil {
				return err
			}
			protocolJSON, err := config.read()
			if err != nil {
				return err
			}
			model, err := setModel.read()
			if err != nil {
				return err
			}
			var out *ent.Product
			err = so.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
				current, err := c.Product.Query().Where(entproduct.Key(args[0])).Only(ctx)
				if ent.IsNotFound(err) {
					return fmt.Errorf("there is no product %q", args[0])
				}
				if err != nil {
					return err
				}
				u := current.Update()
				if agentID != nil {
					if err := offered(ctx, c, *agentID); err != nil {
						return err
					}
					if err := setDefaultAgent(ctx, c, current.ID, *agentID); err != nil {
						return err
					}
				}
				if protocolJSON != nil {
					if err := so.checkProductConfig(current, protocolJSON); err != nil {
						return err
					}
					u.SetProtocolConfig(protocolJSON)
				}
				if model != nil {
					u.SetThingModel(model)
				}
				// On top of the file, if one is given.
				if categoryDefaults {
					thing := current.ThingModel
					if model != nil {
						thing = model
					}
					capabilities, merged, a, err := so.checker().DefaultsFor(ctx, current.Category, current.Capabilities, thing)
					if err != nil {
						return err
					}
					added = a
					u.SetCapabilities(capabilities)
					if len(a.Properties)+len(a.Reads)+len(a.Writes)+len(a.Services) > 0 {
						model = merged
						u.SetThingModel(model)
					}
				}
				if protocolJSON != nil || model != nil {
					config, thing := current.ProtocolConfig, current.ThingModel
					if protocolJSON != nil {
						config = protocolJSON
					}
					if model != nil {
						thing = model
					}
					if err := so.checkModel(current, config, thing); err != nil {
						return err
					}
				}
				if set.Flags().Changed("require-proof") {
					u.SetRequireProof(requireProof)
				}
				if set.Flags().Changed("allow-plaintext-control") {
					u.SetAllowPlaintextControl(allowPlaintext)
				}
				if set.Flags().Changed("default") {
					if isDefault {
						err := c.Product.Update().Where(entproduct.IsDefault(true), entproduct.IDNEQ(current.ID)).
							SetIsDefault(false).Exec(ctx)
						if err != nil {
							return err
						}
					}
					u.SetIsDefault(isDefault)
				}
				out, err = u.Save(ctx)
				return err
			})
			if err != nil {
				return friendly("change the product", err)
			}
			if categoryDefaults {
				return so.printDefaults(ctx, out, added)
			}
			return so.printProduct(ctx, out)
		})
	set.Flags().StringVar(&agent, "agent", "", "id of the default character")
	set.Flags().BoolVar(&isDefault, "default", false, "take devices that call the tenant's domain without a product key")
	set.Flags().BoolVar(&requireProof, "require-proof", false, "activate only devices that prove to hold the key of their serial number")
	set.Flags().BoolVar(&allowPlaintext, "allow-plaintext-control", false, plaintextControlUsage)
	set.Flags().BoolVar(&categoryDefaults, "category-defaults", false,
		"add what the product's category has and the product has not; what is declared stays")
	config.flags(set)
	setModel.flags(set)
	return group("product", "Manage products", create, set)
}

const plaintextControlUsage = "allow writes and service calls over connections that are not encrypted; " +
	"only where a private network or a VPN protects them"

// describe returns what the product's adapter says about how its devices
// connect, if anything.
func (o *operator) describe(p *ent.Product) ([]protocol.ConnectionInfo, error) {
	a, err := o.adapter(p.Protocol)
	if err != nil {
		return nil, err
	}
	d, ok := a.(protocol.ConnectionDescriber)
	if !ok {
		return nil, nil
	}
	return d.DescribeConnection(&core.Product{
		ID: p.ID, TenantID: p.TenantID, Key: p.Key, Name: p.Name, Category: p.Category, Protocol: p.Protocol,
		Capabilities: p.Capabilities, ProtocolConfig: p.ProtocolConfig,
	}), nil
}

// printProduct prints the product key, and on standard error how its devices
// connect. In JSON the latter are members of the object.
func (o *operator) printProduct(ctx context.Context, p *ent.Product) error {
	out, err := o.productJSON(ctx, p)
	if err != nil {
		return err
	}
	lines, err := o.describe(p)
	if err != nil {
		return err
	}
	addConnection(out, lines)
	if !o.json {
		for _, l := range lines {
			fmt.Fprintf(o.errs, "%s: %s\n", l.Name, l.Value)
		}
		if p.AllowPlaintextControl {
			fmt.Fprintln(o.errs, "allow_plaintext_control: true\n"+
				"warning: devices of this product can be controlled over connections that are not encrypted, "+
				"where anyone on the network path can forge or change a command")
		}
	}
	return o.print(p.Key, out)
}

// printDefaults is printProduct with what the defaults of the category added.
func (o *operator) printDefaults(ctx context.Context, p *ent.Product, added product.Added) error {
	out, err := o.productJSON(ctx, p)
	if err != nil {
		return err
	}
	out["added"] = added
	if !o.json {
		for _, l := range []struct {
			what string
			ids  []string
		}{{"capabilities", added.Capabilities}, {"properties", added.Properties}, {"read mappings", added.Reads},
			{"write mappings", added.Writes}, {"services", added.Services}} {
			if len(l.ids) > 0 {
				fmt.Fprintf(o.errs, "added %s: %s\n", l.what, strings.Join(l.ids, ", "))
			}
		}
		if added.Empty() {
			fmt.Fprintln(o.errs, "nothing was missing")
		}
	}
	return o.print(p.Key, out)
}

// addConnection adds the lines to a JSON object, without replacing anything.
func addConnection(object map[string]any, lines []protocol.ConnectionInfo) {
	for _, l := range lines {
		if _, taken := object[l.Name]; !taken {
			object[l.Name] = l.Value
		}
	}
}

func (o *operator) productJSON(ctx context.Context, p *ent.Product) (map[string]any, error) {
	var agentID *uuid.UUID
	settings, err := o.store.Client(ctx).VoiceProductSetting.Query().Where(voiceproductsetting.ProductID(p.ID)).Only(ctx)
	switch {
	case ent.IsNotFound(err):
	case err != nil:
		return nil, fmt.Errorf("read the product: %w", err)
	default:
		agentID = settings.DefaultAgentID
	}
	return map[string]any{
		"product_id": p.ID, "product_key": p.Key, "category": p.Category, "protocol": p.Protocol,
		"provisioning": p.Provisioning, "require_proof": p.RequireProof,
		"allow_plaintext_control": p.AllowPlaintextControl,
		"default_agent_id":        agentID,
	}, nil
}

func newAgentCmd() *cobra.Command {
	o := &operator{}
	var a agentSpec
	var personaFile string
	var wakeReply bool
	create := o.tenantCommand("create", "Create a character; prints its id", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			if personaFile != "" {
				if a.persona != "" {
					return errors.New("give --persona or --persona-file, not both")
				}
				b, err := os.ReadFile(personaFile)
				if err != nil {
					return err
				}
				a.persona = strings.TrimSpace(string(b))
			}
			a.quietOnWake = !wakeReply
			id, err := a.create(ctx, o.store)
			if err != nil {
				return err
			}
			return o.print(id.String(), map[string]any{"agent_id": id})
		})
	f := create.Flags()
	f.StringVar(&a.name, "name", "", "name of the character")
	f.StringVar(&a.persona, "persona", "", "who the character is, for the model")
	f.StringVar(&personaFile, "persona-file", "", "file with the persona")
	f.StringVar(&a.greeting, "greeting", "", greetingUsage)
	f.BoolVar(&wakeReply, "wake-reply", true, wakeReplyUsage)
	f.StringVar(&a.language, "language", "", "language of the conversation (default: the device's)")
	f.StringVar(&a.voice, "voice", "", "id of its voice")
	f.StringVar(&a.llm, "llm", "", "id of a model credential (default: the tenant's)")
	mustSet(create, "name")
	return group("agent", "Manage characters", create, newAgentSetCmd())
}

func newVoiceCmd() *cobra.Command {
	o := &operator{}
	var v voiceSpec
	create := o.tenantCommand("create", "Create a voice; prints its id", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			id, err := v.create(ctx, o.store)
			if err != nil {
				return err
			}
			return o.print(id.String(), map[string]any{"voice_id": id})
		})
	f := create.Flags()
	f.StringVar(&v.name, "name", "", "name of the voice")
	f.StringVar(&v.provider, "provider", "", "speech synthesis provider, such as doubao")
	f.StringVar(&v.voiceID, "voice-id", "", "the provider's id of the voice")
	f.StringVar(&v.language, "language", "", "language it speaks, such as en-US")
	f.StringVar(&v.gender, "gender", "", "female, male, child or neutral")
	mustSet(create, "name", "provider", "voice-id", "language")
	return group("voice", "Manage voices", create)
}

// maxSecret bounds what is read from standard input.
const maxSecret = 16 << 10

func newCredentialCmd() *cobra.Command {
	o := &operator{}
	var p credentialSpec
	var settings, settingsFile, secretEnv string
	var secretStdin bool
	var set *cobra.Command
	set = o.tenantCommand("set", "Create or update a vendor credential; prints its id", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			var err error
			if p.settings, err = readSettings(settings, settingsFile); err != nil {
				return err
			}
			switch {
			case secretEnv != "" && secretStdin:
				return errors.New("give --secret-env or --secret-stdin, not both")
			case secretEnv != "":
				if p.secret = strings.TrimSpace(os.Getenv(secretEnv)); p.secret == "" {
					return fmt.Errorf("--secret-env: the variable %s is empty", secretEnv)
				}
			case secretStdin:
				b, err := io.ReadAll(io.LimitReader(set.InOrStdin(), maxSecret))
				if err != nil {
					return fmt.Errorf("read the secret: %w", err)
				}
				if p.secret = strings.TrimSpace(string(b)); p.secret == "" {
					return errors.New("--secret-stdin: standard input is empty")
				}
			}
			if !set.Flags().Changed("language") {
				p.languages = nil
			}
			sealer, err := o.sealer()
			if err != nil {
				return err
			}
			id, err := p.set(ctx, o.store, sealer)
			if err != nil {
				return err
			}
			return o.print(id.String(), map[string]any{"credential_id": id, "kind": p.kind, "provider": p.provider, "name": p.name})
		})
	f := set.Flags()
	f.StringVar(&p.kind, "kind", "", "asr, llm or tts")
	f.StringVar(&p.provider, "provider", "", "doubao, anthropic, openai_compat, ...")
	f.StringVar(&p.name, "name", "", "name of this credential; setting the same kind and name again replaces it")
	f.StringSliceVar(&p.languages, "language", nil, "languages it is chosen for (default: any)")
	f.BoolVar(&p.isDefault, "default", false, "make it the tenant's default of its kind")
	f.StringVar(&settings, "settings", "", "non-secret settings of the provider, a JSON object")
	f.StringVar(&settingsFile, "settings-file", "", "file with the settings")
	f.StringVar(&secretEnv, "secret-env", "", "read the secret from this environment variable")
	f.BoolVar(&secretStdin, "secret-stdin", false, "read the secret from standard input")
	mustSet(set, "kind", "provider", "name")
	return group("credential", "Manage vendor credentials", set)
}

// readSettings returns nil when no settings are given.
func readSettings(inline, file string) (map[string]any, error) {
	raw := []byte(inline)
	if file != "" {
		if inline != "" {
			return nil, errors.New("give --settings or --settings-file, not both")
		}
		var err error
		if raw, err = os.ReadFile(file); err != nil {
			return nil, err
		}
	} else if inline == "" {
		return nil, nil
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, errors.New("the settings must be a JSON object")
	}
	return m, nil
}

func (o *operator) sealer() (*crypto.Sealer, error) {
	master, err := o.cfg.Security.MasterKeyBytes()
	if err != nil {
		return nil, err
	}
	return crypto.NewSealer(master)
}
