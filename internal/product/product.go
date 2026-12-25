// Package product holds the rules of products: which category, protocol,
// capabilities, thing model, protocol configuration and presentation a product
// may have. The operator commands and the admin API share it.
//
// Functions that take a context need it bound to the tenant.
package product

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/category"
	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/schema"
)

// The reasons of Invalid; they are the codes of a FieldError of the API.
const (
	Required      = "required"
	InvalidFormat = "invalid_format"
	NotAllowed    = "not_allowed"
	TooLong       = "too_long"
)

// Invalid is a refused value. Field is its name in the API.
type Invalid struct {
	Field, Reason string
	Err           error
}

func (e *Invalid) Error() string { return e.Err.Error() }

// Unwrap returns the explanation.
func (e *Invalid) Unwrap() error { return e.Err }

func invalid(field, reason string, err error) error { return &Invalid{field, reason, err} }

// ErrKeyTaken reports a product key that another product has.
var ErrKeyTaken = errors.New("product: the product key is taken")

const (
	// MaxModel bounds a thing model, in bytes.
	MaxModel = 256 << 10
	maxKey   = 128
)

// NewKey returns a random product key that is safe in a URL.
func NewKey() string { return "p" + strings.ToLower(rand.Text()[:11]) }

// ValidKey reports whether key can be part of a URL.
func ValidKey(key string) bool {
	return key != "" && len(key) <= maxKey &&
		strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_") == ""
}

// ParseModel returns a thing model that a person has written without spaces, if
// the platform accepts it.
func ParseModel(raw []byte) (json.RawMessage, error) {
	refuse := func(err error) (json.RawMessage, error) { return nil, invalid("thing_model", InvalidFormat, err) }
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		return refuse(fmt.Errorf("it is not JSON: %w", err))
	}
	if out.Len() > MaxModel {
		return nil, invalid("thing_model", TooLong, fmt.Errorf("it is larger than %d KiB", MaxModel>>10))
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("{")) {
		return refuse(errors.New("it must be a JSON object"))
	}
	model, err := core.ParseThingModelStrict(out.Bytes())
	if err != nil {
		return refuse(err)
	}
	for _, p := range model.Properties {
		if err := checkMapping(p); err != nil {
			return refuse(fmt.Errorf("property %q: %w", p.ID, err))
		}
	}
	for _, s := range model.Services {
		if err := device.CheckInputSchema(s.InputSchema); err != nil {
			return refuse(fmt.Errorf("the input schema of service %q: %w", s.ID, err))
		}
	}
	return out.Bytes(), nil
}

// The sizes of what a mapping of a property names; a tool of a device has a name
// of at most maxMappingName bytes.
const (
	maxMappingName = 128
	maxMappingPath = 512
)

// checkMapping bounds the services, the argument and the path of a property.
func checkMapping(p core.Property) error {
	if r := p.Read; r != nil && (len(r.Service) > maxMappingName || len(r.Path) > maxMappingPath) {
		return fmt.Errorf("read: the service is at most %d bytes and the path %d", maxMappingName, maxMappingPath)
	}
	if w := p.Write; w != nil && (len(w.Service) > maxMappingName || len(w.Argument) > maxMappingName) {
		return fmt.Errorf("write: the service and the argument are at most %d bytes", maxMappingName)
	}
	return nil
}

// checkConfigSize refuses what the store would not take.
func checkConfigSize(config json.RawMessage) error {
	if len(config) > schema.MaxProtocolConfig {
		return invalid("protocol_config", TooLong, fmt.Errorf("it is larger than %d KiB", schema.MaxProtocolConfig>>10))
	}
	return nil
}

// Retryable reports a failure of Create or Update that comes from another change
// going on at the same time, and goes away when the whole transaction is
// repeated.
func Retryable(err error) bool {
	if err == nil {
		return false
	}
	text := err.Error()
	// Two products that became the default at once, or that waited for each
	// other on PostgreSQL.
	return store.IsDuplicate(err) && strings.Contains(text, "product_one_default") ||
		strings.Contains(text, "deadlock detected")
}

// The widgets of a property.
const (
	WidgetNumber = "number"
	WidgetGauge  = "gauge"
	WidgetSwitch = "switch"
	WidgetState  = "state"
)

var widgetTypes = map[string][]core.PropertyType{
	WidgetNumber: {core.TypeInt, core.TypeFloat},
	WidgetGauge:  {core.TypeInt, core.TypeFloat},
	WidgetSwitch: {core.TypeBool},
	WidgetState:  {core.TypeBool, core.TypeEnum, core.TypeString, core.TypeInt},
}

// CheckPresentation checks presentation settings against a thing model.
func CheckPresentation(model core.ThingModel, hints map[string]schema.PropertyHint) error {
	for id, h := range hints {
		p, ok := model.Property(id)
		if !ok {
			return invalid("presentation."+id, "unknown", fmt.Errorf("the thing model has no property %q", id))
		}
		if h.Widget != "" && !slices.Contains(widgetTypes[h.Widget], p.Type) {
			return invalid("presentation."+id+".widget", NotAllowed,
				fmt.Errorf("widget %q does not show a property of type %s", h.Widget, p.Type))
		}
	}
	return nil
}

// prune drops what no longer fits the model.
func prune(model core.ThingModel, hints map[string]schema.PropertyHint) map[string]schema.PropertyHint {
	out := map[string]schema.PropertyHint{}
	for id, h := range hints {
		p, ok := model.Property(id)
		if !ok {
			continue
		}
		if h.Widget != "" && !slices.Contains(widgetTypes[h.Widget], p.Type) {
			h.Widget = ""
		}
		out[id] = h
	}
	return out
}

// Spec is a new product. Empty and nil fields take the defaults of the
// category.
type Spec struct {
	Name, Key, Category    string
	Protocol, Provisioning string
	Capabilities           []string
	BoardTypes             []string
	// ThingModel and ProtocolConfig are JSON objects.
	ThingModel, ProtocolConfig json.RawMessage
	Presentation               map[string]schema.PropertyHint
	RequireProof, Default      bool
	// AllowPlaintext allows control over links that are not encrypted.
	AllowPlaintext bool
}

// Resolve applies the defaults of the category, and checks the category, the
// protocol, the capabilities, the way of provisioning and the key. It does not
// check the thing model or the protocol configuration. The category is a
// registered one or one of the tenant.
func (c Checker) Resolve(ctx context.Context, s *Spec) error {
	kind, ok, err := c.kindOf(ctx, s.Category)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("category", NotAllowed,
			fmt.Errorf("unknown category %q (known: %s)", s.Category, strings.Join(category.Names(), ", ")))
	}
	s.Protocol = cmp.Or(s.Protocol, kind.Protocol)
	s.Provisioning = cmp.Or(s.Provisioning, kind.Provisioning)
	if s.Capabilities == nil {
		s.Capabilities = append([]string{}, kind.Capabilities...)
	}
	if s.ThingModel == nil && len(kind.ThingModel) > 0 {
		s.ThingModel = kind.ThingModel
	}
	if s.Protocol == "" {
		return invalid("protocol", Required,
			fmt.Errorf("the category %q has no protocol of its own: name one", s.Category))
	}
	if s.Provisioning != category.ProvisioningActivationCode && s.Provisioning != category.ProvisioningPreregistered {
		return invalid("provisioning", NotAllowed, fmt.Errorf("the provisioning is %s or %s, not %q",
			category.ProvisioningActivationCode, category.ProvisioningPreregistered, s.Provisioning))
	}
	if !hasProtocol(s.Protocol) {
		return invalid("protocol", NotAllowed, fmt.Errorf("unknown protocol %q (known: %s)", s.Protocol,
			strings.Join(protocol.Registered().Names(), ", ")))
	}
	seen := map[string]bool{}
	for _, c := range s.Capabilities {
		if !slices.Contains(Capabilities(), c) || seen[c] {
			return invalid("capabilities", NotAllowed,
				fmt.Errorf("unknown or repeated capability %q (known: %s)", c, strings.Join(Capabilities(), ", ")))
		}
		seen[c] = true
	}
	if s.Key == "" {
		s.Key = NewKey()
	} else if !ValidKey(s.Key) {
		return invalid("key", InvalidFormat, errors.New("the product key is at most 128 letters, digits, '-' and '_'"))
	}
	return nil
}

// Create checks everything about a new product and stores it.
func (c Checker) Create(ctx context.Context, s Spec) (*ent.Product, error) {
	// What is given is checked; the model of the category is registered checked.
	givenModel := s.ThingModel != nil
	if givenModel {
		model, err := ParseModel(s.ThingModel)
		if err != nil {
			return nil, err
		}
		s.ThingModel = model
	}
	if err := c.Resolve(ctx, &s); err != nil {
		return nil, err
	}
	config := s.ProtocolConfig
	if config == nil {
		config = json.RawMessage(`{}`)
	}
	if err := checkConfigSize(config); err != nil {
		return nil, err
	}
	draft := &ent.Product{Protocol: s.Protocol, ProtocolConfig: config}
	if s.ProtocolConfig != nil {
		if err := c.CheckConfig(draft, config); err != nil {
			return nil, err
		}
	}
	if s.ProtocolConfig != nil || givenModel {
		if err := c.CheckModel(draft, config, s.ThingModel); err != nil {
			return nil, err
		}
	}
	model, err := core.ParseThingModel(s.ThingModel)
	if err != nil {
		return nil, err
	}
	if err := CheckPresentation(model, s.Presentation); err != nil {
		return nil, err
	}
	var out *ent.Product
	err = c.Store.WithTx(ctx, func(ctx context.Context, tx *ent.Client) error {
		if err := claimCategory(ctx, tx, s.Category); err != nil {
			return err
		}
		taken, err := c.keyTaken(ctx, tx, s.Key)
		if err != nil {
			return err
		}
		if taken {
			return ErrKeyTaken
		}
		if s.Default {
			if err := tx.Product.Update().Where(entproduct.IsDefault(true)).SetIsDefault(false).Exec(ctx); err != nil {
				return err
			}
		}
		create := tx.Product.Create().SetKey(s.Key).SetName(s.Name).SetCategory(s.Category).SetProtocol(s.Protocol).
			SetCapabilities(s.Capabilities).SetProvisioning(s.Provisioning).SetIsDefault(s.Default).
			SetRequireProof(s.RequireProof).SetAllowPlaintextControl(s.AllowPlaintext).SetProtocolConfig(config)
		if s.ThingModel != nil {
			create.SetThingModel(s.ThingModel)
		}
		if s.BoardTypes != nil {
			create.SetBoardTypes(s.BoardTypes)
		}
		if s.Presentation != nil {
			create.SetPresentation(s.Presentation)
		}
		out, err = create.Save(ctx)
		return err
	})
	// Keys are unique across tenants, so the look above may miss one.
	if store.IsDuplicate(err) && !Retryable(err) {
		return nil, ErrKeyTaken
	}
	return out, err
}

func (c Checker) keyTaken(ctx context.Context, tx *ent.Client, key string) (bool, error) {
	return tx.Product.Query().Where(entproduct.Key(key)).Exist(ctx)
}

// Change is what can be changed about a product; nil leaves it.
type Change struct {
	Name                       *string
	Disabled                   *bool
	RequireProof, Default      *bool
	AllowPlaintext             *bool
	BoardTypes                 []string
	ThingModel, ProtocolConfig json.RawMessage
	Presentation               map[string]schema.PropertyHint
}

// Update checks and applies a change. A product that does not exist is an
// ent.NotFoundError.
func (c Checker) Update(ctx context.Context, id uuid.UUID, in Change) (*ent.Product, error) {
	if in.ThingModel != nil {
		model, err := ParseModel(in.ThingModel)
		if err != nil {
			return nil, err
		}
		in.ThingModel = model
	}
	if err := checkConfigSize(in.ProtocolConfig); err != nil {
		return nil, err
	}
	var out *ent.Product
	err := c.Store.WithTx(ctx, func(ctx context.Context, tx *ent.Client) error {
		// Written first, which locks the row: another change waits, and then
		// checks against what this one has stored.
		if _, err := tx.Product.Update().Where(entproduct.ID(id)).Save(ctx); err != nil {
			return err
		}
		current, err := tx.Product.Query().Where(entproduct.ID(id)).Only(ctx)
		if err != nil {
			return err
		}
		u := tx.Product.UpdateOneID(id)
		config, raw := current.ProtocolConfig, current.ThingModel
		if in.ProtocolConfig != nil {
			if err := c.CheckConfig(current, in.ProtocolConfig); err != nil {
				return err
			}
			config = in.ProtocolConfig
			u.SetProtocolConfig(config)
		}
		if in.ThingModel != nil {
			raw = in.ThingModel
			u.SetThingModel(raw)
		}
		if in.ProtocolConfig != nil || in.ThingModel != nil {
			if err := c.CheckModel(current, config, raw); err != nil {
				return err
			}
		}
		if in.Presentation != nil || in.ThingModel != nil {
			model, err := core.ParseThingModel(raw)
			if err != nil {
				return err
			}
			if in.Presentation != nil {
				if err := CheckPresentation(model, in.Presentation); err != nil {
					return err
				}
				u.SetPresentation(in.Presentation)
			} else {
				u.SetPresentation(prune(model, current.Presentation))
			}
		}
		if in.Name != nil {
			u.SetName(*in.Name)
		}
		if in.Disabled != nil {
			status := entproduct.StatusActive
			if *in.Disabled {
				status = entproduct.StatusDisabled
			}
			u.SetStatus(status)
		}
		if in.RequireProof != nil {
			u.SetRequireProof(*in.RequireProof)
		}
		if in.AllowPlaintext != nil {
			u.SetAllowPlaintextControl(*in.AllowPlaintext)
		}
		if in.BoardTypes != nil {
			u.SetBoardTypes(in.BoardTypes)
		}
		if in.Default != nil {
			if *in.Default {
				err := tx.Product.Update().Where(entproduct.IsDefault(true), entproduct.IDNEQ(id)).SetIsDefault(false).Exec(ctx)
				if err != nil {
					return err
				}
			}
			u.SetIsDefault(*in.Default)
		}
		out, err = u.Save(ctx)
		return err
	})
	return out, err
}
