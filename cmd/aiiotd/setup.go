package main

import (
	"context"
	"fmt"
	"net"
	"net/url"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/tenant"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

const defaultPersona = "You are a friendly companion inside a toy, talking with a child. " +
	"Answer briefly, in simple and kind words."

// newSetupCmd sets up a standalone installation in one step.
func newSetupCmd() *cobra.Command {
	o := &operator{}
	t := tenantSpec{}
	p := productSpec{category: "ai_toy", isDefault: true}
	a := agentSpec{}
	v := voiceSpec{provider: "doubao", voiceID: defaultDoubaoVoice}
	if demo != nil {
		v.provider, v.voiceID = demo.voiceProvider, demo.voiceID
	}
	cmd := o.command("setup", "Set up a new installation: tenant, brand, product, character and voice", cobra.NoArgs, true,
		func(ctx context.Context, _ []string) error {
			all := tenancy.Bypass(ctx, tenancy.Background)
			exists, err := o.store.Client(all).Tenant.Query().Where(tenant.Slug(t.slug)).Exist(all)
			if err != nil {
				return err
			}
			if exists {
				return fmt.Errorf("there already is a tenant %q: this installation has been set up", t.slug)
			}
			out, plain := map[string]any{}, ""
			// All or nothing, so that a failed setup can be run again.
			err = o.store.WithTx(all, func(tx context.Context, _ *ent.Client) error {
				tenantID, brandID, err := t.create(tx, o.store)
				if err != nil {
					return err
				}
				ctx := tenancy.WithTenant(tx, tenantID)
				if v.language == "" {
					// The tenant's, whatever --locale made it.
					created, err := o.store.Client(ctx).Tenant.Query().Only(ctx)
					if err != nil {
						return err
					}
					v.language = created.DefaultLocale
				}
				voiceID, err := v.create(ctx, o.store)
				if err != nil {
					return err
				}
				a.voice = voiceID.String()
				agentID, err := a.create(ctx, o.store)
				if err != nil {
					return err
				}
				p.agent = agentID.String()
				product, err := p.create(ctx, o.store)
				if err != nil {
					return err
				}
				if demo != nil {
					sealer, err := o.sealer()
					if err != nil {
						return err
					}
					for _, c := range demo.credentials {
						c.isDefault = true
						if _, err := c.set(ctx, o.store, sealer); err != nil {
							return err
						}
					}
				}
				out["tenant_id"], out["brand_id"], out["voice_id"], out["agent_id"] = tenantID, brandID, voiceID, agentID
				out["product_id"], out["product_key"] = product.ID, product.Key
				lines, err := o.describe(product)
				if err != nil {
					return err
				}
				addConnection(out, lines)
				plain = product.Key
				if len(lines) > 0 {
					plain = lines[0].Value
				}
				return nil
			})
			if err != nil {
				return err
			}
			o.advise()
			return o.print(plain, out)
		})
	f := cmd.Flags()
	f.StringVar(&t.name, "name", "My toys", "name of the tenant")
	f.StringVar(&t.slug, "slug", "default", "short lower-case name of the tenant")
	t.flags(cmd)
	f.StringVar(&p.name, "product", "Toy", "name of the product")
	f.BoolVar(&p.requireProof, "require-proof", false, "activate only devices that prove to hold the key of their serial number")
	f.StringVar(&a.name, "agent", "Buddy", "name of the default character")
	f.StringVar(&a.persona, "persona", defaultPersona, "who the character is, for the model")
	f.StringVar(&v.provider, "voice-provider", v.provider, "speech synthesis provider of the voice")
	f.StringVar(&v.voiceID, "voice-id", v.voiceID, "the provider's id of the voice")
	f.StringVar(&v.name, "voice-name", "Default voice", "name of the voice")
	f.StringVar(&v.language, "voice-language", "", "language of the voice (default: the tenant's)")
	return cmd
}

// advise tells on standard error what is still to be done.
func (o *operator) advise() {
	if demo == nil {
		fmt.Fprintln(o.errs, "Next: add vendor credentials with `aiiotd credential set` for asr, llm and tts.")
	} else {
		fmt.Fprintln(o.errs, "Demo build: fake vendors are set up; no accounts are needed.")
	}
	u, err := url.Parse(o.cfg.HTTP.PublicURL)
	if err != nil {
		return
	}
	ip := net.ParseIP(u.Hostname())
	if u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()) {
		fmt.Fprintln(o.errs, "This address only works on this machine: for a real toy, set http.public_url "+
			"(AIIOT_HTTP__PUBLIC_URL) to an address it can reach and use that in place of this one.")
	}
}
