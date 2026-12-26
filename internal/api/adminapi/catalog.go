package adminapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/catalog"
	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/product"
)

type catalogBody struct {
	Categories        []kindBody       `json:"categories"`
	Protocols         []protocolBody   `json:"protocols"`
	Capabilities      []capabilityBody `json:"capabilities"`
	ProvisioningModes []string         `json:"provisioning_modes"`
}

type kindBody struct {
	Key          string         `json:"key"`
	Name         string         `json:"name,omitempty"`
	Protocol     *string        `json:"protocol"`
	Capabilities []string       `json:"capabilities"`
	Provisioning string         `json:"provisioning"`
	ThingModel   thingModelBody `json:"thing_model"`
	// The rest is of a category of the tenant.
	Custom bool              `json:"custom,omitzero"`
	ID     *uuid.UUID        `json:"id,omitempty"`
	Names  map[string]string `json:"names,omitempty"`
	Icon   string            `json:"icon,omitempty"`
	Color  string            `json:"color,omitempty"`
}

type protocolBody struct {
	Key                 string `json:"key"`
	Name                string `json:"name,omitempty"`
	ChecksConfig        bool   `json:"checks_config"`
	ChecksThingModel    bool   `json:"checks_thing_model"`
	ChecksAddresses     bool   `json:"checks_addresses"`
	FixedKeyFormat      bool   `json:"fixed_key_format"`
	DescribesConnection bool   `json:"describes_connection"`
	TakesFirmware       bool   `json:"takes_firmware"`
	// Absent for a protocol that nothing is recorded about.
	Transports []string `json:"transports,omitempty"`
	// Those of the transports that no gateway node serves at present.
	Unserved      []string `json:"unserved_transports,omitempty"`
	BehindGateway *bool    `json:"behind_gateway,omitempty"`
	ConfigKind    string   `json:"config_kind,omitempty"`
}

type capabilityBody struct {
	Key  string `json:"key"`
	Name string `json:"name,omitempty"`
}

// label is the name of something that registers itself, when the catalogue has
// one; clients use their own or the key otherwise.
func label(lang, group, key string) string {
	if !catalog.Has(lang, group+"."+key) {
		return ""
	}
	return catalog.Text(lang, group+"."+key)
}

func checker(d *Deps) product.Checker {
	return product.Checker{Config: d.Infra.Config, Store: d.Infra.Store, Log: d.Infra.Log}
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.TenantOrPlatform(http.MethodGet, "/catalog", iam.ProductRead, func(c *Call) (rest.Response, error) {
			lang := c.Language()
			out := catalogBody{Categories: []kindBody{}, Protocols: []protocolBody{}, Capabilities: []capabilityBody{},
				ProvisioningModes: []string{category.ProvisioningActivationCode, category.ProvisioningPreregistered}}
			for _, key := range category.Names() {
				k, ok := category.Lookup(key)
				if !ok {
					continue
				}
				model, err := core.ParseThingModel(k.ThingModel)
				if err != nil {
					return rest.Response{}, err
				}
				out.Categories = append(out.Categories, kindBody{Key: key, Name: label(lang, "category", key),
					Protocol: nullable(k.Protocol), Capabilities: append([]string{}, k.Capabilities...),
					Provisioning: k.Provisioning, ThingModel: thingModelView(model)})
			}
			if c.Tenant != uuid.Nil {
				t, _, err := d.IAM.Tenant(c.Context(), c.Tenant)
				if err != nil {
					return rest.Response{}, err
				}
				own, err := checker(d).CustomCategories(c.Context())
				if err != nil {
					return rest.Response{}, err
				}
				for _, k := range own {
					if _, ok := category.Lookup(k.Key); ok {
						continue
					}
					out.Categories = append(out.Categories, kindBody{Key: k.Key,
						Name: product.DisplayName(k.Names, c.Language(), t.DefaultLocale), Capabilities: []string{},
						Provisioning: category.ProvisioningActivationCode, ThingModel: thingModelView(core.ThingModel{}),
						Custom: true, ID: &k.ID, Names: k.Names, Icon: k.Icon, Color: k.Color})
				}
			}
			adapters, err := checker(d).Adapters()
			if err != nil {
				return rest.Response{}, err
			}
			for _, a := range adapters {
				b := protocolBody{Key: a.Name, Name: label(lang, "protocol", a.Name),
					ChecksConfig: a.ChecksConfig, ChecksThingModel: a.ChecksModel, ChecksAddresses: a.ChecksAddresses,
					FixedKeyFormat: a.NormalizesKeys, DescribesConnection: a.DescribesConnection,
					TakesFirmware: d.takesFirmware(a.Name)}
				if t := a.Traits; t != nil {
					b.Transports, b.BehindGateway, b.ConfigKind = t.Transports, &t.BehindGateway, t.ConfigKind
					for _, transport := range t.Optional {
						if !d.Downlink.Served(c.Context(), a.Name, transport) {
							b.Unserved = append(b.Unserved, transport)
						}
					}
				}
				out.Protocols = append(out.Protocols, b)
			}
			for _, key := range product.Capabilities() {
				out.Capabilities = append(out.Capabilities, capabilityBody{Key: key, Name: label(lang, "capability", key)})
			}
			return rest.OK(out)
		})
	})
}
