package adminapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicegroup"
)

const maxAssigned = 100

type groupBody struct {
	ID       uuid.UUID  `json:"id"`
	ParentID *uuid.UUID `json:"parent_id"`
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	// ChildCount and DeviceCount count what is directly in the group.
	ChildCount  int       `json:"child_count"`
	DeviceCount int       `json:"device_count"`
	CreatedAt   time.Time `json:"created_at"`
}

type groupDetail struct {
	groupBody
	// Path is from the top down to the parent.
	Path []groupRef `json:"path"`
}

type groupRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func groupViews(ctx context.Context, d *Deps, rows []*ent.DeviceGroup) ([]groupBody, error) {
	c := d.Infra.Store.Client(ctx)
	ids := make([]uuid.UUID, len(rows))
	for i, g := range rows {
		ids[i] = g.ID
	}
	var children []struct {
		ParentID uuid.UUID `json:"parent_id"`
		Count    int       `json:"count"`
	}
	err := c.DeviceGroup.Query().Where(devicegroup.ParentIDIn(ids...)).GroupBy(devicegroup.FieldParentID).
		Aggregate(ent.Count()).Scan(ctx, &children)
	if err != nil {
		return nil, err
	}
	var devices []struct {
		GroupID uuid.UUID `json:"group_id"`
		Count   int       `json:"count"`
	}
	err = c.Device.Query().Where(entdevice.GroupIDIn(ids...)).GroupBy(entdevice.FieldGroupID).
		Aggregate(ent.Count()).Scan(ctx, &devices)
	if err != nil {
		return nil, err
	}
	childCount, deviceCount := map[uuid.UUID]int{}, map[uuid.UUID]int{}
	for _, r := range children {
		childCount[r.ParentID] = r.Count
	}
	for _, r := range devices {
		deviceCount[r.GroupID] = r.Count
	}
	out := make([]groupBody, len(rows))
	for i, g := range rows {
		out[i] = groupBody{ID: g.ID, ParentID: g.ParentID, Name: g.Name, Kind: g.Kind,
			ChildCount: childCount[g.ID], DeviceCount: deviceCount[g.ID], CreatedAt: g.CreatedAt.UTC()}
	}
	return out, nil
}

func oneGroup(ctx context.Context, d *Deps, id uuid.UUID) (groupDetail, error) {
	var out groupDetail
	path, err := device.GroupPath(ctx, d.Infra.Store, id)
	if errors.Is(err, device.ErrNoGroup) {
		return out, rest.E(http.StatusNotFound, groupNotFound)
	}
	if err != nil {
		return out, err
	}
	views, err := groupViews(ctx, d, path[len(path)-1:])
	if err != nil {
		return out, err
	}
	out.groupBody, out.Path = views[0], []groupRef{}
	for _, g := range path[:len(path)-1] {
		out.Path = append(out.Path, groupRef{ID: g.ID, Name: g.Name})
	}
	return out, nil
}

type newGroup struct {
	Name     *string `json:"name"`
	Kind     *string `json:"kind"`
	ParentID *string `json:"parent_id"`

	parent *uuid.UUID
}

func (b *newGroup) Validate(f *rest.Fields) {
	if f.Required("name", b.Name) {
		checkName(f, "name", *b.Name, 1)
	}
	checkName(f, "kind", value(b.Kind), 0)
	b.parent = bodyID(f, "parent_id", b.ParentID)
}

type groupUpdate struct {
	Name     *string `json:"name"`
	Kind     *string `json:"kind"`
	ParentID *string `json:"parent_id"`

	parent *uuid.UUID
}

func (b *groupUpdate) Validate(f *rest.Fields) {
	if b.Name != nil {
		checkName(f, "name", *b.Name, 1)
	}
	checkName(f, "kind", value(b.Kind), 0)
	b.parent = bodyID(f, "parent_id", b.ParentID)
}

type assignment struct {
	DeviceIDs []string `json:"device_ids"`

	ids []uuid.UUID
}

func (b *assignment) Validate(f *rest.Fields) {
	switch {
	case len(b.DeviceIDs) == 0:
		f.Add("device_ids", iam.Required)
	case len(b.DeviceIDs) > maxAssigned:
		f.Add("device_ids", iam.TooLong)
	default:
		for _, s := range b.DeviceIDs {
			id, err := uuid.Parse(s)
			if err != nil {
				f.Add("device_ids", iam.InvalidFormat)
				return
			}
			b.ids = append(b.ids, id)
		}
	}
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodGet, "/groups", iam.GroupRead, func(c *Call) (rest.Response, error) {
			var parent uuid.UUID
			if err := parameters(func(f *rest.Fields) { parent = queryID(c, f, "parent_id") }); err != nil {
				return rest.Response{}, err
			}
			page, offset, err := c.OffsetPage("groups", c.Query("parent_id"))
			if err != nil {
				return rest.Response{}, err
			}
			q := d.Infra.Store.Client(c.Context()).DeviceGroup.Query().
				Order(devicegroup.ByName(), devicegroup.ByID()).Offset(offset).Limit(page.Fetch())
			if parent == uuid.Nil {
				q.Where(devicegroup.ParentIDIsNil())
			} else {
				q.Where(devicegroup.ParentID(parent))
			}
			rows, err := q.All(c.Context())
			if err != nil {
				return rest.Response{}, err
			}
			views, err := groupViews(c.Context(), d, rows)
			if err != nil {
				return rest.Response{}, err
			}
			list, err := rest.PaginateOffset(page, offset, views, func(b groupBody) groupBody { return b })
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(list)
		})

		rt.Tenant(http.MethodPost, "/groups", iam.GroupManage, func(c *Call) (rest.Response, error) {
			var in newGroup
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				var made *ent.DeviceGroup
				err := change(c, d, "group.create", "group", func(ctx context.Context) (_ uuid.UUID, _ map[string]any, err error) {
					made, err = registry(d).CreateGroup(ctx, device.GroupSpec{Name: *in.Name, Kind: value(in.Kind), Parent: in.parent})
					if errors.Is(err, device.ErrNoGroup) {
						err = rest.Field("parent_id", iam.NotAllowed)
					}
					if err != nil {
						return uuid.Nil, nil, err
					}
					return made.ID, map[string]any{"name": made.Name}, nil
				})
				if err != nil {
					return rest.Response{}, err
				}
				out, err := oneGroup(c.Context(), d, made.ID)
				if err != nil {
					return rest.Response{}, err
				}
				return rest.Created(out)
			})
		})

		rt.Tenant(http.MethodGet, "/groups/{group_id}", iam.GroupRead, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("group_id", groupNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			out, err := oneGroup(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodPatch, "/groups/{group_id}", iam.GroupManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("group_id", groupNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in groupUpdate
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			if c.EmptyObject() {
				return rest.Response{}, rest.Field("body", iam.Required)
			}
			u := device.GroupChange{Name: in.Name, Kind: in.Kind, Move: in.ParentID != nil, Parent: in.parent}
			// Two moves that would make a cycle wait for each other, and the
			// database ends one, which then sees what the other has done.
			for attempt := 1; ; attempt++ {
				err = change(c, d, "group.update", "group", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
					_, err := registry(d).UpdateGroup(ctx, id, u)
					if errors.Is(err, device.ErrNoGroup) {
						err = rest.Field("parent_id", iam.NotAllowed)
					}
					return id, changedMembers(c), err
				})
				if _, refusal := errors.AsType[*rest.Error](err); err == nil || refusal || attempt == 3 {
					break
				}
			}
			if err != nil {
				return rest.Response{}, err
			}
			out, err := oneGroup(c.Context(), d, id)
			if err != nil {
				return rest.Response{}, err
			}
			return rest.OK(out)
		})

		rt.Tenant(http.MethodDelete, "/groups/{group_id}", iam.GroupManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("group_id", groupNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			err = change(c, d, "group.delete", "group", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				return id, nil, registry(d).DeleteGroup(ctx, id)
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})

		rt.Tenant(http.MethodPost, "/groups/{group_id}/devices", iam.GroupManage, func(c *Call) (rest.Response, error) {
			id, err := c.PathID("group_id", groupNotFound)
			if err != nil {
				return rest.Response{}, err
			}
			var in assignment
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			err = change(c, d, "group.assign", "group", func(ctx context.Context) (uuid.UUID, map[string]any, error) {
				err := registry(d).Assign(ctx, id, in.ids)
				if errors.Is(err, device.ErrUnknownDevice) {
					err = rest.Field("device_ids", iam.NotAllowed)
				}
				return id, map[string]any{"device_ids": in.DeviceIDs}, err
			})
			if err != nil {
				return rest.Response{}, err
			}
			return rest.NoContent()
		})
	})
}
