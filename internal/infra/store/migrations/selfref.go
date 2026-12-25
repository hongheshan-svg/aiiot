package migrations

import (
	"cmp"
	"slices"

	atlas "ariga.io/atlas/sql/schema"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql/schema"
)

// Plan returns what planning the schema on this database needs, for a new
// migration as for creating the tables directly: the tables to hand to ent and
// the options that go with them. The result is Tables, whatever the database.
//
// PostgreSQL wants the unique index on (tenant_id, id) to exist when a key of a
// table onto itself is declared, and a plan creates indexes after their table.
// So those keys are left out of the tables and put back into the planned
// changes, behind the table. SQLite does not care, and could not add them
// later.
func (d Dialect) Plan() ([]*schema.Table, []schema.MigrateOption, error) {
	tables, err := Tables()
	if err != nil || d.Name != dialect.Postgres {
		return tables, nil, err
	}
	self := map[string][]*schema.ForeignKey{}
	for _, t := range tables {
		t.ForeignKeys = slices.DeleteFunc(t.ForeignKeys, func(fk *schema.ForeignKey) bool {
			own := fk.RefTable.Name == t.Name && len(fk.Columns) > 1
			if own {
				self[t.Name] = append(self[t.Name], fk)
			}
			return own
		})
	}
	return tables, []schema.MigrateOption{schema.WithDiffHook(addAfterTables(self))}, nil
}

// addAfterTables adds the keys to the desired state, and moves those of new
// tables behind all the changes.
func addAfterTables(self map[string][]*schema.ForeignKey) schema.DiffHook {
	return func(next schema.Differ) schema.Differ {
		return schema.DiffFunc(func(current, desired *atlas.Schema) ([]atlas.Change, error) {
			added := map[*atlas.ForeignKey]bool{}
			for _, t := range desired.Tables {
				for _, fk := range self[t.Name] {
					key := atlas.NewForeignKey(fk.Symbol).SetTable(t).SetRefTable(t).
						SetOnUpdate(atlas.NoAction).SetOnDelete(atlas.ReferenceOption(cmp.Or(fk.OnDelete, schema.NoAction)))
					for i := range fk.Columns {
						column, _ := t.Column(fk.Columns[i].Name)
						ref, _ := t.Column(fk.RefColumns[i].Name)
						key.AddColumns(column).AddRefColumns(ref)
					}
					t.AddForeignKeys(key)
					added[key] = true
				}
			}
			changes, err := next.Diff(current, desired)
			if err != nil {
				return nil, err
			}
			var later []atlas.Change
			for i, change := range changes {
				add, ok := change.(*atlas.AddTable)
				if !ok {
					continue
				}
				table := *add.T
				table.ForeignKeys = nil
				var keys []atlas.Change
				for _, fk := range add.T.ForeignKeys {
					if added[fk] {
						keys = append(keys, &atlas.AddForeignKey{F: fk})
					} else {
						table.ForeignKeys = append(table.ForeignKeys, fk)
					}
				}
				if keys != nil {
					changes[i] = &atlas.AddTable{T: &table, Extra: add.Extra}
					later = append(later, &atlas.ModifyTable{T: add.T, Changes: keys})
				}
			}
			return append(changes, later...), nil
		})
	}
}
