package adminapi

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"net/http"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
)

type auditBody struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ActorType string    `json:"actor_type"`
	ActorID   string    `json:"actor_id"`
	// ActorName is the user name of a console account of this tenant, else "".
	ActorName  string         `json:"actor_name"`
	Action     string         `json:"action"`
	TargetType string         `json:"target_type"`
	TargetID   string         `json:"target_id"`
	Outcome    string         `json:"outcome"`
	IP         string         `json:"ip"`
	Detail     jsontext.Value `json:"detail"`
}

// auditViews renders entries, reading the names of their actors in one go.
// Unless whole is set, the addresses of app users are shortened: a tenant has
// no need to know which connection of theirs a person signed in from.
func auditViews(ctx context.Context, d *Deps, rows []*ent.AuditLog, whole bool) ([]auditBody, error) {
	var ids []uuid.UUID
	for _, r := range rows {
		if id, err := uuid.Parse(r.ActorID); err == nil && r.ActorType == iam.ActorAdmin {
			ids = append(ids, id)
		}
	}
	accounts, err := d.Infra.Store.Client(ctx).AdminUser.Query().Where(adminuser.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, a := range accounts {
		names[a.ID.String()] = a.Username
	}
	out := make([]auditBody, len(rows))
	for i, r := range rows {
		b := auditBody{ID: r.ID, CreatedAt: r.CreatedAt.UTC(), ActorType: string(r.ActorType), ActorID: r.ActorID,
			ActorName: names[r.ActorID], Action: r.Action, TargetType: r.TargetType, TargetID: r.TargetID,
			Outcome: string(r.Outcome), IP: r.IP, Detail: jsontext.Value(`{}`)}
		if !whole && r.ActorType == iam.ActorUser {
			b.IP = networkOf(r.IP)
		}
		if len(r.Detail) > 0 {
			raw, err := json.Marshal(r.Detail)
			if err != nil {
				return nil, err
			}
			if v := deviceJSON(raw); v != nil {
				b.Detail = v
			}
		}
		out[i] = b
	}
	return out, nil
}

// networkOf is the network of an address, /24 for IPv4 and /48 for IPv6, and
// "" for what is no address.
func networkOf(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	a = a.Unmap().WithZone("")
	bits := 48
	if a.Is4() {
		bits = 24
	}
	p, err := a.Prefix(bits)
	if err != nil {
		return ""
	}
	return p.String()
}

func init() {
	register(func(rt *Routes, d *Deps) {
		// A tenant's log only: a platform administrator names the tenant.
		rt.Tenant(http.MethodGet, "/audit-logs", iam.AuditRead, func(c *Call) (rest.Response, error) {
			var f iam.AuditFilter
			err := parameters(func(p *rest.Fields) {
				f.ActorType = queryOne(c, p, "actor_type", iam.ActorAdmin, iam.ActorUser, iam.ActorSystem)
				f.ActorID = queryID(c, p, "actor_id")
				f.Action, f.TargetType = queryText(c, p, "action"), queryText(c, p, "target_type")
				f.TargetID = queryText(c, p, "target_id")
				f.Outcome = queryOne(c, p, "outcome", "success", "failure")
				f.From, f.To = queryTime(c, p, "from", time.Time{}), queryTime(c, p, "to", time.Time{})
			})
			if err != nil {
				return rest.Response{}, err
			}
			page, err := c.Page("audit-logs", c.Query("actor_type"), c.Query("actor_id"), c.Query("action"),
				c.Query("target_type"), c.Query("target_id"), c.Query("outcome"), c.Query("from"), c.Query("to"))
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := d.IAM.AuditEntries(c.Context(), f, page.After, page.Fetch())
			if err != nil {
				return rest.Response{}, err
			}
			views, err := auditViews(c.Context(), d, rows, c.Account.Role == iam.PlatformAdmin)
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.Paginate(page, views, func(b auditBody) uuid.UUID { return b.ID },
				func(b auditBody) auditBody { return b })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})
	})
}
