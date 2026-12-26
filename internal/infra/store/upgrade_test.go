package store_test

import (
	"database/sql"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"ariga.io/atlas/sql/postgres"
	atlas "ariga.io/atlas/sql/schema"
	"ariga.io/atlas/sql/sqlite"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/migrations"
)

// unwritable lists tables that no release before a migration could write, so
// that the migration may assume them empty.
var unwritable = map[string]bool{
	"firmware_upgrades/ota_records": true,
}

// satisfy makes a row agree with the check constraints of its table. A new
// constraint may need a line here.
var satisfy = map[string]func(row map[string]any){
	// Rows never refer to their own table, and only a child has an address.
	"devices": func(row map[string]any) { row["address"] = "" },
	"admin_users": func(row map[string]any) {
		if row["tenant_id"] == nil {
			row["role"] = "platform_admin"
		}
	},
	"end_users": func(row map[string]any) {
		if row["email"] == nil {
			row["email"] = uuid.NewString()
		}
	},
	"voices": func(row map[string]any) {
		if row["owner_user_id"] != nil {
			row["kind"] = "cloned"
		}
	},
	"agents": func(row map[string]any) { row["is_template"] = row["owner_user_id"] == nil },
	"pending_commands": func(row map[string]any) {
		if row["service"] != nil {
			row["kind"] = "service"
		} else {
			row["service"], row["kind"] = "", "other"
		}
	},
}

// A database that is in use has rows. Every migration is applied, in order, to
// one that has rows in every table, as they were before it: two in each, one
// with all columns set and one with what may be left out left out.
func TestMigrationsKeepData(t *testing.T) {
	eachServer(t, func(t *testing.T, s server) {
		ms, err := migrations.Load(s.dialect)
		require.NoError(t, err)
		db := s.raw
		if s.dialect.Name == migrations.SQLite.Name {
			// As the store migrates: tables are rebuilt without enforcement.
			db = rawDB(t, "sqlite", "file:"+string(s.cfg.DSN)+"?_pragma=foreign_keys(0)&_txlock=immediate")
			db.SetMaxOpenConns(1)
		}
		apply := func(n int) {
			require.NoError(t, migrations.Apply(t.Context(), s.dialect, db, ms[:n], slog.New(slog.DiscardHandler)),
				"%s on a database with rows", ms[n-1])
		}
		apply(1)
		seed := seeder{t: t, s: s, db: db}
		for n := 2; n <= len(ms); n++ {
			before := seed.fill(ms[n-1].Name)
			cols, dump := map[string]string{}, map[string][]string{}
			for _, tb := range seed.tables() {
				var names []string
				for _, c := range tb.Columns {
					names = append(names, `"`+c.Name+`"`)
				}
				cols[tb.Name] = strings.Join(names, ",")
				dump[tb.Name] = seed.dump(tb.Name, cols[tb.Name])
			}
			apply(n)
			for table, c := range cols {
				if n != len(ms) {
					break
				}
				require.Equal(t, dump[table], seed.dump(table, c), "%s changed rows of %s", ms[n-1], table)
			}
			t.Log(s.dialect.Name, ms[n-1].Name, "compared tables", len(cols), "agents with voice", seed.query(`SELECT count(*) FROM agents WHERE voice_id IS NOT NULL`))
			if s.dialect.Name == migrations.SQLite.Name {
				require.Equal(t, 0, seed.query(`SELECT count(*) FROM pragma_foreign_key_check`))
			}
			for table, rows := range before {
				if seed.has(table) {
					require.Equal(t, rows, seed.count(table), "%s lost rows of %s", ms[n-1], table)
				}
			}
		}
		require.NoError(t, s.open(t))
	})
}

type seeder struct {
	t  *testing.T
	s  server
	db *sql.DB
	n  int
}

func (s *seeder) tables() []*atlas.Table {
	open := postgres.Open
	if s.s.dialect.Name == migrations.SQLite.Name {
		open = sqlite.Open
	}
	drv, err := open(s.db)
	require.NoError(s.t, err)
	sch, err := drv.InspectSchema(s.t.Context(), "", nil)
	require.NoError(s.t, err)
	return slices.DeleteFunc(sch.Tables, func(t *atlas.Table) bool { return t.Name == "schema_migrations" })
}

func (s *seeder) has(table string) bool {
	return slices.ContainsFunc(s.tables(), func(t *atlas.Table) bool { return t.Name == table })
}

func (s *seeder) count(table string) (n int) {
	require.NoError(s.t, s.db.QueryRowContext(s.t.Context(), `SELECT count(*) FROM "`+table+`"`).Scan(&n))
	return n
}

// fill puts rows into the empty tables, parents first, and returns how many
// each table has.
func (s *seeder) fill(migration string) map[string]int {
	out := map[string]int{}
	todo := s.tables()
	done := map[string]bool{}
	// A table is ready when what it must refer to is filled.
	ready := func(t *atlas.Table, optional bool) bool {
		for _, fk := range t.ForeignKeys {
			required := !slices.ContainsFunc(fk.Columns, func(c *atlas.Column) bool { return c.Type.Null })
			if fk.RefTable.Name != t.Name && !done[fk.RefTable.Name] && (required || optional) {
				return false
			}
		}
		return true
	}
	for len(todo) > 0 {
		i := slices.IndexFunc(todo, func(t *atlas.Table) bool { return ready(t, true) })
		if i < 0 {
			i = slices.IndexFunc(todo, func(t *atlas.Table) bool { return ready(t, false) })
		}
		require.GreaterOrEqual(s.t, i, 0, "tables that require one another")
		t := todo[i]
		todo = slices.Delete(todo, i, i+1)
		done[t.Name] = true
		if s.count(t.Name) == 0 && !unwritable[migration+"/"+t.Name] {
			s.insert(t, 0, false)
			s.insert(t, 1, true)
		}
		out[t.Name] = s.count(t.Name)
	}
	return out
}

// insert adds row number i, which refers to row i of the tables it refers to.
// A bare row leaves out what may be left out.
func (s *seeder) insert(t *atlas.Table, i int, bare bool) {
	values := map[string]any{}
	for _, c := range t.Columns {
		if bare && (c.Type.Null || c.Default != nil) {
			continue
		}
		values[c.Name] = s.value(t, c)
	}
	for _, fk := range t.ForeignKeys {
		if slices.ContainsFunc(fk.Columns, func(c *atlas.Column) bool { _, set := values[c.Name]; return c.Type.Null && !set }) {
			continue
		}
		cols := make([]string, len(fk.RefColumns))
		dest := make([]any, len(fk.RefColumns))
		got := make([]any, len(fk.RefColumns))
		for j, c := range fk.RefColumns {
			cols[j], dest[j] = `"`+c.Name+`"`, &got[j]
		}
		err := s.db.QueryRowContext(s.t.Context(), fmt.Sprintf(`SELECT %s FROM "%s" ORDER BY "%s" LIMIT 1 OFFSET %d`,
			strings.Join(cols, ", "), fk.RefTable.Name, fk.RefColumns[len(cols)-1].Name, i)).Scan(dest...)
		if err == sql.ErrNoRows || fk.RefTable.Name == t.Name {
			for _, c := range fk.Columns {
				if c.Type.Null {
					delete(values, c.Name)
				}
			}
			continue
		}
		require.NoError(s.t, err)
		for j, c := range fk.Columns {
			if b, ok := got[j].([16]byte); ok {
				got[j] = uuid.UUID(b).String()
			}
			values[c.Name] = got[j]
		}
	}
	if fn := satisfy[t.Name]; fn != nil {
		fn(values)
	}
	var cols, marks []string
	var args []any
	for name, v := range values {
		cols, args = append(cols, `"`+name+`"`), append(args, v)
		marks = append(marks, fmt.Sprintf("$%d", len(args)))
	}
	_, err := s.db.ExecContext(s.t.Context(), fmt.Sprintf(`INSERT INTO "%s" (%s) VALUES (%s)`,
		t.Name, strings.Join(cols, ", "), strings.Join(marks, ", ")), args...)
	require.NoError(s.t, err, "a row of %s", t.Name)
}

// value is one that no other row has, of the type of a column.
func (s *seeder) value(t *atlas.Table, c *atlas.Column) any {
	s.n++
	switch typ := c.Type.Type.(type) {
	case *atlas.BoolType:
		return s.n%2 == 0
	case *atlas.IntegerType, *atlas.DecimalType, *atlas.FloatType:
		return s.n
	case *atlas.StringType:
		return fmt.Sprintf("v %d", s.n)
	case *atlas.TimeType:
		return "2026-01-02 03:04:05+00:00"
	case *atlas.JSONType:
		return "{}"
	case *atlas.BinaryType:
		return []byte{byte(s.n)}
	case *atlas.UUIDType:
		// In the order of the rows, which is how a row finds its parents.
		return fmt.Sprintf("00000000-0000-0000-0000-%012d", s.n)
	default:
		s.t.Fatalf("%s.%s: no value for %T (%s)", t.Name, c.Name, typ, c.Type.Raw)
		return nil
	}
}

func (s *seeder) query(q string) (n int) {
	if err := s.db.QueryRowContext(s.t.Context(), q).Scan(&n); err != nil {
		return -1
	}
	return n
}

func (s *seeder) dump(table, cols string) (out []string) {
	rows, err := s.db.QueryContext(s.t.Context(), `SELECT `+cols+` FROM "`+table+`"`)
	require.NoError(s.t, err)
	defer rows.Close()
	names, _ := rows.Columns()
	for rows.Next() {
		v := make([]any, len(names))
		p := make([]any, len(names))
		for i := range v {
			p[i] = &v[i]
		}
		require.NoError(s.t, rows.Scan(p...))
		out = append(out, fmt.Sprintf("%v", v))
	}
	slices.Sort(out)
	return out
}
