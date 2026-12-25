package adminapi

// Bulk registration of devices. The rows are registered in one transaction,
// which is rolled back if any of them is refused, or for a dry run: what is
// checked is what would be done, and there are no partial imports.

import (
	"context"
	"encoding/csv"
	"encoding/json/jsontext"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/api/rest"
	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

const (
	maxImportRows = 1000
	maxImportBody = 2 << 20
)

// importRow is one device of an import. The members are also the columns of
// the CSV form.
type importRow struct {
	ProductKey   string `json:"product_key"`
	DeviceKey    string `json:"device_key"`
	SerialNumber string `json:"serial_number"`
	Name         string `json:"name"`
	GroupID      string `json:"group_id"`
	// The gateway the device sits behind: one that exists, or one of the same
	// import, by its key and, if several products have that key, its product.
	GatewayKey        string         `json:"gateway_key"`
	GatewayProductKey string         `json:"gateway_product_key"`
	Address           string         `json:"address"`
	ProtocolConfig    jsontext.Value `json:"protocol_config"`
}

var importColumns = map[string]func(*importRow, string){
	"product_key":         func(r *importRow, v string) { r.ProductKey = v },
	"device_key":          func(r *importRow, v string) { r.DeviceKey = v },
	"serial_number":       func(r *importRow, v string) { r.SerialNumber = v },
	"name":                func(r *importRow, v string) { r.Name = v },
	"group_id":            func(r *importRow, v string) { r.GroupID = v },
	"gateway_key":         func(r *importRow, v string) { r.GatewayKey = v },
	"gateway_product_key": func(r *importRow, v string) { r.GatewayProductKey = v },
	"address":             func(r *importRow, v string) { r.Address = v },
	"protocol_config": func(r *importRow, v string) {
		if v != "" {
			r.ProtocolConfig = jsontext.Value(v)
		}
	},
}

// parseCSV reads a table whose first line names the columns.
func parseCSV(text string) ([]importRow, *rest.FieldError) {
	refuse := func(code, detail string) ([]importRow, *rest.FieldError) {
		return nil, &rest.FieldError{Field: "csv", Code: code, Detail: clip(detail)}
	}
	in := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	header, err := in.Read()
	if err != nil {
		return refuse(iam.InvalidFormat, "there is no header line")
	}
	columns := make([]func(*importRow, string), len(header))
	var named []string
	for i, name := range header {
		name = strings.TrimSpace(name)
		if columns[i] = importColumns[name]; columns[i] == nil || slices.Contains(named, name) {
			return refuse(unknownValue, "unknown or repeated column "+name)
		}
		named = append(named, name)
	}
	var out []importRow
	for {
		record, err := in.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return refuse(iam.InvalidFormat, err.Error())
		}
		if len(out) == maxImportRows {
			return refuse(iam.TooLong, "too many rows")
		}
		var r importRow
		for i, v := range record {
			columns[i](&r, strings.TrimSpace(v))
		}
		out = append(out, r)
	}
}

type importRequest struct {
	// ProductKey is the product of the rows that name none.
	ProductKey *string     `json:"product_key"`
	DryRun     *bool       `json:"dry_run"`
	Devices    []importRow `json:"devices"`
	CSV        *string     `json:"csv"`

	rows []importRow
}

func (b *importRequest) Validate(f *rest.Fields) {
	switch {
	case (b.Devices == nil) == (b.CSV == nil):
		f.Add("devices", iam.Required)
		return
	case b.CSV != nil:
		rows, refused := parseCSV(*b.CSV)
		if refused != nil {
			f.Add(refused.Field, refused.Code)
			return
		}
		b.rows = rows
	default:
		b.rows = b.Devices
	}
	field := "devices"
	if b.CSV != nil {
		field = "csv"
	}
	switch {
	case len(b.rows) == 0:
		f.Add(field, iam.Required)
	case len(b.rows) > maxImportRows:
		f.Add(field, iam.TooLong)
	}
}

type rowError struct {
	// Row counts the devices, or the lines of CSV after the header, from 1.
	Row   int    `json:"row"`
	Field string `json:"field,omitempty"`
	// Code is that of a FieldError, or of a problem such as
	// device.already_exists.
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

type importReport struct {
	DryRun bool `json:"dry_run"`
	Total  int  `json:"total"`
	Valid  int  `json:"valid"`
	// Imported is 0 for a dry run and when any row is refused.
	Imported int        `json:"imported"`
	Errors   []rowError `json:"errors"`
}

// errRollback ends the transaction of an import that is not to be kept.
var errRollback = errors.New("adminapi: import not kept")

// The member of a row that a refusal is about, where its code says it.
var rowFields = map[string]string{
	"device.already_exists":     "device_key",
	"product.not_preregistered": "product_key",
	"device.nested_parent":      "gateway_key",
	"device.address_taken":      "address",
	"device.protocol_mismatch":  "gateway_key",
	"device.not_behind_gateway": "gateway_key",
}

// rowRefusal turns a refusal of the registry into what the report says; ok is
// false for a failure, which ends the import.
func rowRefusal(row int, err error) (rowError, bool) {
	e, ok := errors.AsType[*rest.Error](refuse(err))
	if !ok {
		return rowError{}, false
	}
	out := rowError{Row: row, Code: e.Code, Field: rowFields[e.Code]}
	if len(e.Fields) > 0 {
		f := e.Fields[0]
		out.Field, out.Code, out.Detail = f.Field, f.Code, f.Detail
		if f.Field == "parent_id" {
			out.Field = "gateway_key"
		}
	}
	return out, true
}

// importer registers the rows of one import inside its transaction.
type importer struct {
	d        *Deps
	client   *ent.Client
	products map[string]*ent.Product
	// made holds the devices registered so far that are not behind a gateway.
	made []madeDevice
}

type madeDevice struct {
	id           uuid.UUID
	product, key string
}

// product finds a product by key; nil means there is none.
func (m *importer) product(ctx context.Context, key string) (*ent.Product, error) {
	if p, ok := m.products[key]; ok {
		return p, nil
	}
	p, err := m.client.Product.Query().Where(entproduct.Key(key)).Only(ctx)
	if ent.IsNotFound(err) {
		p, err = nil, nil
	}
	if err == nil {
		m.products[key] = p
	}
	return p, err
}

// gateway finds the gateway a row names, first among the rows registered, then
// among the devices there are.
func (m *importer) gateway(ctx context.Context, row importRow) (uuid.UUID, *rowError, error) {
	refuse := func(code, detail string) (uuid.UUID, *rowError, error) {
		return uuid.Nil, &rowError{Field: "gateway_key", Code: code, Detail: detail}, nil
	}
	var found []uuid.UUID
	for _, g := range m.made {
		if strings.EqualFold(g.key, row.GatewayKey) && (row.GatewayProductKey == "" || g.product == row.GatewayProductKey) {
			found = append(found, g.id)
		}
	}
	if len(found) == 0 {
		q := m.client.Device.Query().Where(entdevice.DeviceKey(row.GatewayKey), entdevice.ParentIDIsNil())
		if row.GatewayProductKey != "" {
			q.Where(entdevice.HasProductWith(entproduct.Key(row.GatewayProductKey)))
		}
		ids, err := q.Limit(2).IDs(ctx)
		if err != nil {
			return uuid.Nil, nil, err
		}
		found = ids
	}
	switch len(found) {
	case 0:
		return refuse(unknownValue, "there is no such gateway")
	case 1:
		return found[0], nil, nil
	}
	return refuse(iam.NotAllowed, "several products have a gateway with this key: name gateway_product_key")
}

// register registers one row; a *rowError is a refusal of it.
func (m *importer) register(ctx context.Context, n int, row importRow, defaultProduct string) (*rowError, error) {
	refused := func(field, code string) (*rowError, error) {
		return &rowError{Row: n, Field: field, Code: code}, nil
	}
	key := row.ProductKey
	if key == "" {
		key = defaultProduct
	}
	switch {
	case key == "":
		return refused("product_key", iam.Required)
	case row.DeviceKey == "":
		return refused("device_key", iam.Required)
	case len(row.DeviceKey) > 128:
		return refused("device_key", iam.TooLong)
	case row.SerialNumber != "" && !device.ValidSerial(row.SerialNumber):
		return refused("serial_number", iam.InvalidFormat)
	case !device.ValidName(row.Name):
		return refused("name", iam.InvalidFormat)
	case len(row.Address) > 128:
		return refused("address", iam.TooLong)
	case row.GatewayKey != "" && row.Address == "":
		return refused("address", iam.Required)
	case row.GatewayKey == "" && row.Address != "":
		return refused("gateway_key", iam.Required)
	}
	var fields rest.Fields
	config := object(&fields, "protocol_config", row.ProtocolConfig)
	if len(fields.List()) > 0 || len(config) > 0 && !row.ProtocolConfig.IsValid() {
		return refused("protocol_config", iam.InvalidFormat)
	}
	var group *uuid.UUID
	if row.GroupID != "" {
		id, err := uuid.Parse(row.GroupID)
		if err != nil {
			return refused("group_id", iam.InvalidFormat)
		}
		group = &id
	}
	p, err := m.product(ctx, key)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return refused("product_key", unknownValue)
	}
	reg := device.Registration{ProductID: p.ID, Key: row.DeviceKey, SerialNumber: row.SerialNumber, Name: row.Name,
		GroupID: group, Address: row.Address, ProtocolConfig: config}
	if row.GatewayKey != "" {
		id, refusal, err := m.gateway(ctx, row)
		if refusal != nil {
			refusal.Row = n
			return refusal, nil
		}
		if err != nil {
			return nil, err
		}
		reg.ParentID = &id
	}
	made, err := registry(m.d).Register(ctx, reg)
	if err != nil {
		if r, ok := rowRefusal(n, err); ok {
			return &r, nil
		}
		return nil, err
	}
	if made.ParentID == nil {
		m.made = append(m.made, madeDevice{made.ID, key, made.DeviceKey})
	}
	return nil, nil
}

// runImport registers all rows and keeps them if none is refused and the
// request is no dry run.
func runImport(c *Call, d *Deps, in *importRequest) (importReport, error) {
	var out importReport
	err := d.Infra.Store.WithTx(c.Context(), func(ctx context.Context, client *ent.Client) error {
		out = importReport{DryRun: set(in.DryRun), Total: len(in.rows), Errors: []rowError{}}
		m := &importer{d: d, client: client, products: map[string]*ent.Product{}}
		// The gateways and the devices on their own first, so that a row may
		// name a gateway that comes later.
		for _, behind := range []bool{false, true} {
			for i, row := range in.rows {
				if (row.GatewayKey != "") != behind {
					continue
				}
				refusal, err := m.register(ctx, i+1, row, value(in.ProductKey))
				if err != nil {
					return err
				}
				if refusal != nil {
					out.Errors = append(out.Errors, *refusal)
				}
			}
		}
		slices.SortFunc(out.Errors, func(a, b rowError) int { return a.Row - b.Row })
		out.Valid = out.Total - len(out.Errors)
		if len(out.Errors) > 0 || out.DryRun {
			return errRollback
		}
		out.Imported = out.Total
		keys := []string{}
		for key := range m.products {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		return d.IAM.Audit(ctx, event(c, "device.import", "device", uuid.Nil,
			map[string]any{"imported": out.Imported, "product_keys": keys}))
	})
	if errors.Is(err, errRollback) {
		err = nil
	}
	return out, err
}

func init() {
	register(func(rt *Routes, d *Deps) {
		rt.Tenant(http.MethodPost, "/devices/import", iam.DeviceManage, func(c *Call) (rest.Response, error) {
			var in importRequest
			if err := c.Decode(&in); err != nil {
				return rest.Response{}, err
			}
			return c.Idempotent(c.Account.ID.String(), func() (rest.Response, error) {
				var out importReport
				// As for one registration: of two of one key at once, the
				// second fails on the index, and repeated it says which it was.
				err := retried(store.IsDuplicate, func() (err error) {
					out, err = runImport(c, d, &in)
					return err
				})
				if err != nil {
					return rest.Response{}, err
				}
				return rest.OK(out)
			})
		}, rest.MaxBody(maxImportBody))
	})
}
