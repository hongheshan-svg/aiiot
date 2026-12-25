package adminapi

import (
	"net/http"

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
}

type protocolBody struct {
	Key                 string `json:"key"`
	Name                string `json:"name,omitempty"`
	ChecksConfig        bool   `json:"checks_config"`
	ChecksThingModel    bool   `json:"checks_thing_model"`
	ChecksAddresses     bool   `json:"checks_addresses"`
	FixedKeyFormat      bool   `json:"fixed_key_format"`
	DescribesConnection bool   `json:"describes_connection"`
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
			adapters, err := checker(d).Adapters()
			if err != nil {
				return rest.Response{}, err
			}
			for _, a := range adapters {
				out.Protocols = append(out.Protocols, protocolBody{Key: a.Name, Name: label(lang, "protocol", a.Name),
					ChecksConfig: a.ChecksConfig, ChecksThingModel: a.ChecksModel, ChecksAddresses: a.ChecksAddresses,
					FixedKeyFormat: a.NormalizesKeys, DescribesConnection: a.DescribesConnection})
			}
			for _, key := range product.Capabilities() {
				out.Capabilities = append(out.Capabilities, capabilityBody{Key: key, Name: label(lang, "capability", key)})
			}
			return rest.OK(out)
		})
	})
}
