package main

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/devicegroup"
)

func newGroupCmd() *cobra.Command {
	return group("group", "Manage device groups, such as projects and sites", newGroupCreateCmd(), newGroupListCmd())
}

func newGroupCreateCmd() *cobra.Command {
	o := &operator{}
	var name, parent, kind string
	cmd := o.tenantCommand("create", "Create a device group; prints its id", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			parentID, err := parseID("parent", parent)
			if err != nil {
				return err
			}
			id := store.NewID()
			err = o.store.Client(ctx).DeviceGroup.Create().SetID(id).SetName(name).SetKind(kind).
				SetNillableParentID(parentID).Exec(ctx)
			if err != nil {
				return friendly("create the group", err)
			}
			return o.print(id.String(), map[string]any{"group_id": id})
		})
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "name of the group")
	f.StringVar(&parent, "parent", "", "id of the group it belongs to")
	f.StringVar(&kind, "kind", "", "what it is, such as project or site")
	mustSet(cmd, "name")
	return cmd
}

type groupRow struct {
	ID     uuid.UUID  `json:"group_id"`
	Parent *uuid.UUID `json:"parent_id"`
	Kind   string     `json:"kind"`
	Name   string     `json:"name"`
}

func newGroupListCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("list", "List device groups: id, parent, kind, name", cobra.NoArgs,
		func(ctx context.Context, _ []string) error {
			rows := []groupRow{}
			q := func() *ent.DeviceGroupQuery {
				return o.store.Client(ctx).DeviceGroup.Query().Order(ent.Asc(devicegroup.FieldID)).Limit(listPage)
			}
			page, err := q().All(ctx)
			for err == nil && len(page) > 0 {
				for _, g := range page {
					rows = append(rows, groupRow{ID: g.ID, Parent: g.ParentID, Kind: g.Kind, Name: g.Name})
				}
				page, err = q().Where(devicegroup.IDGT(page[len(page)-1].ID)).All(ctx)
			}
			if err != nil {
				return fmt.Errorf("list groups: %w", err)
			}
			if o.json {
				return o.print("", rows)
			}
			for _, r := range rows {
				parent := "-"
				if r.Parent != nil {
					parent = r.Parent.String()
				}
				if _, err := fmt.Fprintf(o.out, "%s\t%s\t%s\t%s\n", r.ID, parent, dash(r.Kind), r.Name); err != nil {
					return err
				}
			}
			return nil
		})
}
