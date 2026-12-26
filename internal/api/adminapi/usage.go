package adminapi

// Metered usage, summed per calendar day of the tenant. The table holds what
// voice conversations use; other kinds of usage have no columns yet, which is
// why the answer names its kinds instead of having a member for each.

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/usagerecord"
)

// maxUsageDays bounds the range of one request.
const maxUsageDays = 366

type usageAmount struct {
	Kind     string  `json:"kind"`
	Quantity float64 `json:"quantity"`
	// PlatformQuantity is the part of Quantity done with the platform's
	// account.
	PlatformQuantity float64 `json:"platform_quantity"`
}

type usageDay struct {
	Day   string        `json:"day"`
	Usage []usageAmount `json:"usage"`
}

type usageBody struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Timezone string `json:"timezone"`
	// Days has the days with a record only.
	Days   []usageDay    `json:"days"`
	Totals []usageAmount `json:"totals"`
}

var usageKinds = []string{usagerecord.FieldAsrSeconds, usagerecord.FieldTtsChars,
	usagerecord.FieldLlmInputTokens, usagerecord.FieldLlmOutputTokens}

func usageOf(ctx context.Context, d *Deps, from, to string) ([]usageDay, []usageAmount, error) {
	var rows []struct {
		Day    string  `json:"day"`
		Source string  `json:"source"`
		ASR    float64 `json:"asr_seconds"`
		TTS    float64 `json:"tts_chars"`
		Input  float64 `json:"llm_input_tokens"`
		Output float64 `json:"llm_output_tokens"`
	}
	sums := make([]ent.AggregateFunc, len(usageKinds))
	for i, k := range usageKinds {
		sums[i] = ent.As(ent.Sum(k), k)
	}
	err := d.Infra.Store.Client(ctx).UsageRecord.Query().Where(usagerecord.DayGTE(from), usagerecord.DayLTE(to)).
		GroupBy(usagerecord.FieldDay, usagerecord.FieldSource).Aggregate(sums...).Scan(ctx, &rows)
	if err != nil {
		return nil, nil, err
	}
	days, totals := []usageDay{}, make([]usageAmount, len(usageKinds))
	for i, k := range usageKinds {
		totals[i].Kind = k
	}
	byDay := map[string][]usageAmount{}
	for _, r := range rows {
		amounts, ok := byDay[r.Day]
		if !ok {
			amounts = make([]usageAmount, len(usageKinds))
			for i, k := range usageKinds {
				amounts[i].Kind = k
			}
			byDay[r.Day] = amounts
		}
		for i, q := range []float64{r.ASR, r.TTS, r.Input, r.Output} {
			amounts[i].Quantity += q
			totals[i].Quantity += q
			if r.Source == string(usagerecord.SourcePlatform) {
				amounts[i].PlatformQuantity += q
				totals[i].PlatformQuantity += q
			}
		}
	}
	for day, amounts := range byDay {
		days = append(days, usageDay{Day: day, Usage: amounts})
	}
	slices.SortFunc(days, func(a, b usageDay) int { return strings.Compare(a.Day, b.Day) })
	return days, totals, nil
}

func queryDay(c *Call, f *rest.Fields, name string, unset time.Time) time.Time {
	v := c.Query(name)
	if v == "" {
		return unset
	}
	t, err := time.Parse(time.DateOnly, v)
	if err != nil || t.Year() < 1970 {
		f.Add(name, iam.InvalidFormat)
		return unset
	}
	return t
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/usage", iam.UsageRead, func(c *Call) (rest.Response, error) {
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
			out := usageBody{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Timezone: t.Timezone}
			if out.Days, out.Totals, err = usageOf(c.Context(), d, out.From, out.To); err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})
	})
}
