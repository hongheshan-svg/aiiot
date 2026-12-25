package schema

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"
	// Time zone names must validate also where the system has no database.
	_ "time/tzdata"

	"entgo.io/ent"
	"entgo.io/ent/schema/field"
	"golang.org/x/text/language"

	"github.com/hongheshan-svg/aiiot/internal/category"
)

const defaultLocale = "zh-CN"

// locale accepts a BCP 47 tag in canonical spelling, such as "zh-CN", which is
// what core.ParseLanguage returns.
func locale(s string) error {
	t, err := language.Parse(s)
	if err != nil || t == language.Und || s == "mul" || t.String() != s {
		return fmt.Errorf("%q is not a canonical BCP 47 language tag", s)
	}
	return nil
}

// country accepts an ISO 3166-1 alpha-2 code.
func country(s string) error {
	r, err := language.ParseRegion(s)
	if err != nil || len(s) != 2 || r.String() != s || !r.IsCountry() || r.IsPrivateUse() || r.Canonicalize() != r {
		return fmt.Errorf("%q is not an upper-case ISO 3166-1 alpha-2 country code", s)
	}
	return nil
}

// timeZone accepts an IANA name. "Local" would mean something else on every
// machine.
func timeZone(s string) error {
	if s == "" || s == "Local" {
		return fmt.Errorf("%q is not an IANA time zone", s)
	}
	_, err := time.LoadLocation(s)
	return err
}

var callingCodeRE = regexp.MustCompile(`^\+[1-9][0-9]{0,2}$`)

func callingCode(s string) error {
	if !callingCodeRE.MatchString(s) {
		return fmt.Errorf("%q is not a country calling code such as +86", s)
	}
	return nil
}

func loginMethod(s string) error {
	if s != "sms" && s != "email" {
		return fmt.Errorf("%q is not a login method", s)
	}
	return nil
}

var protocolNameRE = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)

func protocolName(s string) error {
	if len(s) > 32 || !protocolNameRE.MatchString(s) {
		return errors.New("must be a lower-case name of at most 32 characters")
	}
	return nil
}

// categoryName accepts the same form of name as protocolName.
func categoryName(s string) error { return protocolName(s) }

func provisioning(s string) error {
	if s != category.ProvisioningActivationCode && s != category.ProvisioningPreregistered {
		return fmt.Errorf("%q is not a way of provisioning", s)
	}
	return nil
}

func maxBytes(n int) func(string) error {
	return func(s string) error {
		if len(s) > n {
			return fmt.Errorf("must be at most %d bytes", n)
		}
		return nil
	}
}

// maxProtocolConfig bounds a protocol_config, in bytes.
const maxProtocolConfig = 256 << 10

// protocolConfig is what a protocol adapter needs beyond the thing model, such
// as a register map or a slave address. The store does not interpret it.
func protocolConfig() ent.Field {
	return field.JSON("protocol_config", json.RawMessage{}).Default(json.RawMessage(`{}`)).
		Comment("Read by the protocol adapter: a JSON object of at most 256 KiB.")
}

// checkProtocolConfig validates protocol_config, for which ent has no field
// validator. Appending is refused: it would get past the check.
func checkProtocolConfig(next ent.Mutator) ent.Mutator {
	return ent.MutateFunc(func(ctx context.Context, m ent.Mutation) (ent.Value, error) {
		if a, ok := m.(interface {
			AppendedProtocolConfig() (json.RawMessage, bool)
		}); ok {
			if _, appended := a.AppendedProtocolConfig(); appended {
				return nil, fmt.Errorf("%s %s: protocol_config can only be replaced", m.Op(), m.Type())
			}
		}
		if v, ok := m.Field("protocol_config"); ok {
			raw, ok := v.(json.RawMessage)
			if !ok || len(raw) > maxProtocolConfig || !json.Valid(raw) || bytes.TrimSpace(raw)[0] != '{' {
				return nil, fmt.Errorf("%s %s: protocol_config must be a JSON object of at most %d bytes", m.Op(), m.Type(), maxProtocolConfig)
			}
		}
		return next.Mutate(ctx, m)
	})
}

// optional lets the empty string, meaning unknown, pass.
func optional(valid func(string) error) func(string) error {
	return func(s string) error {
		if s == "" {
			return nil
		}
		return valid(s)
	}
}

// each checks every element and rejects repetitions.
func each(valid func(string) error) func([]string) error {
	return func(list []string) error {
		for i, s := range list {
			if err := valid(s); err != nil {
				return err
			}
			if slices.Contains(list[:i], s) {
				return fmt.Errorf("%q is listed twice", s)
			}
		}
		return nil
	}
}

// nonEmpty is each for a list that needs at least one element.
func nonEmpty(valid func(string) error) func([]string) error {
	return func(list []string) error {
		if len(list) == 0 {
			return errors.New("must not be empty")
		}
		return each(valid)(list)
	}
}
