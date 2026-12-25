package device

// The tree of device groups.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicegroup"
)

// Errors of the group tree, besides ErrNoGroup.
var (
	// ErrGroupNotEmpty: the group has devices or groups in it.
	ErrGroupNotEmpty = errors.New("device: the group is not empty")
	// ErrGroupCycle: a group cannot be moved into itself or a group within it.
	ErrGroupCycle = errors.New("device: a group cannot be moved into itself")
	// ErrGroupTooDeep: the tree has a bounded depth.
	ErrGroupTooDeep = errors.New("device: the groups are nested too deeply")
)

// MaxGroupDepth bounds the number of groups on a path from the top.
const MaxGroupDepth = 32

// GroupSpec is a new group.
type GroupSpec struct {
	Name, Kind string
	// Parent is nil at the top.
	Parent *uuid.UUID
}

func checkGroupText(name, kind *string) error {
	if name != nil && (*name == "" || !ValidName(*name)) {
		return fmt.Errorf("%w: name", ErrInvalid)
	}
	if kind != nil && !ValidName(*kind) {
		return fmt.Errorf("%w: kind", ErrInvalid)
	}
	return nil
}

// CreateGroup adds a group.
func (r *Registry) CreateGroup(ctx context.Context, in GroupSpec) (out *ent.DeviceGroup, err error) {
	if err := checkGroupText(&in.Name, &in.Kind); err != nil {
		return nil, err
	}
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if in.Parent != nil {
			path, err := groupPath(ctx, c, *in.Parent)
			if err != nil {
				return err
			}
			if len(path) >= MaxGroupDepth {
				return ErrGroupTooDeep
			}
		}
		out, err = c.DeviceGroup.Create().SetName(in.Name).SetKind(in.Kind).SetNillableParentID(in.Parent).Save(ctx)
		return err
	})
	return out, err
}

// groupPath returns a group and those above it, from the top down. It touches
// every row first, so that in a transaction the path cannot change before the
// commit.
func groupPath(ctx context.Context, c *ent.Client, id uuid.UUID) ([]*ent.DeviceGroup, error) {
	var path []*ent.DeviceGroup
	for at := &id; at != nil; {
		if len(path) > MaxGroupDepth {
			return nil, ErrGroupTooDeep
		}
		if slices.ContainsFunc(path, func(g *ent.DeviceGroup) bool { return g.ID == *at }) {
			return nil, ErrGroupCycle
		}
		n, err := c.DeviceGroup.Update().Where(devicegroup.ID(*at)).Save(ctx)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, ErrNoGroup
		}
		g, err := c.DeviceGroup.Query().Where(devicegroup.ID(*at)).Only(ctx)
		if err != nil {
			return nil, err
		}
		path = append(path, g)
		at = g.ParentID
	}
	slices.Reverse(path)
	return path, nil
}

// subtreeHeight counts the levels of a group and those within it, as far as that
// matters for MaxGroupDepth. The caller has written the group's row, so nothing
// can be put below it until the transaction ends: whoever tries walks up
// through that row.
func subtreeHeight(ctx context.Context, c *ent.Client, id uuid.UUID) (int, error) {
	height, level := 0, []uuid.UUID{id}
	for len(level) > 0 && height <= MaxGroupDepth {
		height++
		var below []uuid.UUID
		for part := range slices.Chunk(level, 1000) {
			ids, err := c.DeviceGroup.Query().Where(devicegroup.ParentIDIn(part...)).IDs(ctx)
			if err != nil {
				return 0, err
			}
			below = append(below, ids...)
		}
		level = below
	}
	return height, nil
}

// GroupPath returns a group and those above it, from the top down. It does not
// judge the depth: what is stored can always be read.
func GroupPath(ctx context.Context, s *store.Store, id uuid.UUID) ([]*ent.DeviceGroup, error) {
	var path []*ent.DeviceGroup
	seen := map[uuid.UUID]bool{}
	for at := &id; at != nil && !seen[*at]; {
		seen[*at] = true
		g, err := s.Client(ctx).DeviceGroup.Query().Where(devicegroup.ID(*at)).Only(ctx)
		if ent.IsNotFound(err) {
			return nil, ErrNoGroup
		}
		if err != nil {
			return nil, err
		}
		path = append(path, g)
		at = g.ParentID
	}
	slices.Reverse(path)
	return path, nil
}

// GroupChange is what can be changed about a group; nil leaves it.
type GroupChange struct {
	Name, Kind *string
	// Move puts the group under Parent, or with a nil Parent at the top.
	Move   bool
	Parent *uuid.UUID
}

// UpdateGroup renames or moves a group. Two moves that would make a cycle
// between them wait for each other's rows, and the database ends one of them
// with an error; repeating it then finds the cycle.
func (r *Registry) UpdateGroup(ctx context.Context, id uuid.UUID, in GroupChange) (out *ent.DeviceGroup, err error) {
	if err := checkGroupText(in.Name, in.Kind); err != nil {
		return nil, err
	}
	err = r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		u := c.DeviceGroup.Update().Where(devicegroup.ID(id))
		if in.Name != nil {
			u.SetName(*in.Name)
		}
		if in.Kind != nil {
			u.SetKind(*in.Kind)
		}
		// The database refuses a group as its own parent before anything else
		// can be said about it.
		own := in.Move && in.Parent != nil && *in.Parent == id
		if in.Move && !own {
			if in.Parent == nil {
				u.ClearParentID()
			} else {
				u.SetParentID(*in.Parent)
			}
		}
		// The write comes first, so that the group is locked.
		n, err := u.Save(ctx)
		if err != nil {
			if store.IsBadReference(err) {
				return ErrNoGroup
			}
			return err
		}
		if n == 0 {
			return ErrUnknownGroup
		}
		if own {
			return ErrGroupCycle
		}
		if in.Move && in.Parent != nil {
			// The walk up from the new parent comes back to the group if it
			// was within it.
			path, err := groupPath(ctx, c, *in.Parent)
			if err != nil {
				return err
			}
			// The groups within the moved one move along.
			height, err := subtreeHeight(ctx, c, id)
			if err != nil {
				return err
			}
			if len(path)+height > MaxGroupDepth {
				return ErrGroupTooDeep
			}
		}
		out, err = c.DeviceGroup.Query().Where(devicegroup.ID(id)).Only(ctx)
		return err
	})
	return out, err
}

// ErrUnknownGroup: the group that is to be changed does not exist. ErrNoGroup
// is for a group that a change refers to.
var ErrUnknownGroup = errors.New("device: unknown group")

// DeleteGroup removes an empty group.
func (r *Registry) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	err := r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		used, err := c.Device.Query().Where(entdevice.GroupID(id)).Exist(ctx)
		if err != nil {
			return err
		}
		if !used {
			if used, err = c.DeviceGroup.Query().Where(devicegroup.ParentID(id)).Exist(ctx); err != nil {
				return err
			}
		}
		if used {
			return ErrGroupNotEmpty
		}
		n, err := c.DeviceGroup.Delete().Where(devicegroup.ID(id)).Exec(ctx)
		if err == nil && n == 0 {
			return ErrUnknownGroup
		}
		return err
	})
	if store.IsBadReference(err) { // something came in meanwhile
		return ErrGroupNotEmpty
	}
	return err
}

// Assign puts devices into a group. All of them must exist, or none is moved.
func (r *Registry) Assign(ctx context.Context, group uuid.UUID, devices []uuid.UUID) error {
	devices = slices.Clone(devices)
	slices.SortFunc(devices, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	devices = slices.Compact(devices)
	err := r.store.WithTx(ctx, func(ctx context.Context, c *ent.Client) error {
		if n, err := c.DeviceGroup.Update().Where(devicegroup.ID(group)).Save(ctx); err != nil || n == 0 {
			return cmp.Or(err, ErrUnknownGroup)
		}
		n, err := c.Device.Update().Where(entdevice.IDIn(devices...)).SetGroupID(group).Save(ctx)
		if err == nil && n != len(devices) {
			return ErrUnknownDevice
		}
		return err
	})
	return err
}

// Subtree returns the id of a group and of every group within it. A group that
// does not exist has a subtree of itself alone.
func Subtree(ctx context.Context, s *store.Store, id uuid.UUID) ([]uuid.UUID, error) {
	out, level := []uuid.UUID{id}, []uuid.UUID{id}
	// Bounded by the depth of the tree, which also ends a walk over data that
	// some fault has made a cycle of.
	for depth := 1; len(level) > 0 && depth < MaxGroupDepth; depth++ {
		var below []uuid.UUID
		for part := range slices.Chunk(level, 1000) {
			ids, err := s.Client(ctx).DeviceGroup.Query().Where(devicegroup.ParentIDIn(part...)).IDs(ctx)
			if err != nil {
				return nil, fmt.Errorf("device: subtree: %w", err)
			}
			below = append(below, ids...)
		}
		out, level = append(out, below...), below
	}
	return out, nil
}
