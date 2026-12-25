package adminapi

// The group tree with the counts of each subtree, so that a console can show
// sites without reading their devices.

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicegroup"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/predicate"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

type groupNode struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parent_id"`
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	// DeviceCount counts what is directly in the group; the others count the
	// group with all those within it.
	DeviceCount    int `json:"device_count"`
	SubtreeDevices int `json:"subtree_device_count"`
	SubtreeOnline  int `json:"subtree_online_count"`
	SubtreeAlarmed int `json:"subtree_alarmed_count"`
}

type groupTree struct {
	rest.List[groupNode]
	// Total counts all groups, and Ungrouped the devices in none.
	Total     int `json:"total"`
	Ungrouped int `json:"ungrouped_device_count"`
}

type groupCounts struct{ direct, devices, online, alarmed int }

// countGroups counts devices by group: of those that pass where, how many
// there are, how many are online and how many have an active alarm.
func countGroups(ctx context.Context, d *Deps, where []predicate.Device) (direct map[uuid.UUID]*groupCounts, ungrouped int, err error) {
	c := d.Infra.Store.Client(ctx)
	direct = map[uuid.UUID]*groupCounts{}
	for i, more := range [][]predicate.Device{nil, {entdevice.Online(true)}, {withActiveAlarm(false)}} {
		var rows []struct {
			GroupID uuid.UUID `json:"group_id"`
			Count   int       `json:"count"`
		}
		err := c.Device.Query().Where(append(append([]predicate.Device{entdevice.GroupIDNotNil()}, where...), more...)...).
			GroupBy(entdevice.FieldGroupID).Aggregate(ent.Count()).Scan(ctx, &rows)
		if err != nil {
			return nil, 0, err
		}
		for _, r := range rows {
			n := direct[r.GroupID]
			if n == nil {
				n = &groupCounts{}
				direct[r.GroupID] = n
			}
			switch i {
			case 0:
				n.direct, n.devices = r.Count, r.Count
			case 1:
				n.online = r.Count
			case 2:
				n.alarmed = r.Count
			}
		}
	}
	ungrouped, err = c.Device.Query().Where(append([]predicate.Device{entdevice.GroupIDIsNil()}, where...)...).Count(ctx)
	return direct, ungrouped, err
}

// subtreeCounts adds what each group holds to every group above it.
func subtreeCounts(ctx context.Context, d *Deps, direct map[uuid.UUID]*groupCounts) (map[uuid.UUID]groupCounts, error) {
	// Ids only: the tree is small beside the devices in it.
	var rows []struct {
		ID       uuid.UUID  `json:"id"`
		ParentID *uuid.UUID `json:"parent_id"`
	}
	err := d.Infra.Store.Client(ctx).DeviceGroup.Query().
		Select(devicegroup.FieldID, devicegroup.FieldParentID).Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	parents := map[uuid.UUID]uuid.UUID{}
	for _, r := range rows {
		if r.ParentID != nil {
			parents[r.ID] = *r.ParentID
		}
	}
	out := map[uuid.UUID]groupCounts{}
	for id, n := range direct {
		sum := out[id]
		sum.direct = n.direct
		out[id] = sum
		seen := map[uuid.UUID]bool{}
		for at, ok := id, true; ok && !seen[at]; at, ok = parents[at] {
			seen[at] = true
			sum := out[at]
			sum.devices, sum.online, sum.alarmed = sum.devices+n.devices, sum.online+n.online, sum.alarmed+n.alarmed
			out[at] = sum
		}
	}
	return out, nil
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/group-tree", iam.GroupRead, func(c *Call) (rest.Response, error) {
			var categories string
			if err := parameters(func(f *rest.Fields) { categories = queryText(c, f, "category") }); err != nil {
				return rest.Response{}, err
			}
			page, offset, err := c.OffsetPage("group-tree", categories)
			if err != nil {
				return rest.Response{}, err
			}
			var where []predicate.Device
			if categories != "" {
				where = append(where, entdevice.HasProductWith(entproduct.CategoryIn(strings.Split(categories, ",")...)))
			}
			direct, ungrouped, err := countGroups(c.Context(), d, where)
			if err != nil {
				return rest.Response{}, err
			}
			counts, err := subtreeCounts(c.Context(), d, direct)
			if err != nil {
				return rest.Response{}, err
			}
			client := d.Infra.Store.Client(c.Context())
			total, err := client.DeviceGroup.Query().Count(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			rows, err := client.DeviceGroup.Query().Order(devicegroup.ByName(), devicegroup.ByID()).
				Offset(offset).Limit(page.Fetch()).All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			views := make([]groupNode, len(rows))
			for i, g := range rows {
				n := counts[g.ID]
				views[i] = groupNode{ID: g.ID, ParentID: g.ParentID, Name: g.Name, Kind: g.Kind, DeviceCount: n.direct,
					SubtreeDevices: n.devices, SubtreeOnline: n.online, SubtreeAlarmed: n.alarmed}
			}
			list, err := rest.PaginateOffset(page, offset, views, func(n groupNode) groupNode { return n })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(groupTree{List: list, Total: total, Ungrouped: ungrouped})
		})
	})
}
