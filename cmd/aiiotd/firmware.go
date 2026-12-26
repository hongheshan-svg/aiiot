package main

// The firmware library from the command line, on the database and the object
// store directly. Campaigns and single devices are the console's.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entfirmware "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/firmware"
	entproduct "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/product"
)

// library builds the firmware service of an operator command, with the object
// store open until done is called.
func (o *operator) library(ctx context.Context) (s *firmware.Service, done func() error, err error) {
	inf := &infra.Infra{Config: o.cfg, Store: o.store, Log: o.log()}
	if inf.Blob, err = infra.OpenBlob(ctx, o.cfg, inf.Log); err != nil {
		return nil, nil, fmt.Errorf("open the object store: %w", err)
	}
	s, err = firmware.FromInfra(inf, upgradeSupport(inf))
	if err != nil {
		return nil, nil, errors.Join(err, inf.Blob.Close())
	}
	return s, inf.Blob.Close, nil
}

type firmwareRow struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	Component string `json:"component"`
	Board     string `json:"board_type"`
	Status    string `json:"status"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
}

func firmwareRowOf(f *ent.Firmware) firmwareRow {
	return firmwareRow{ID: f.ID.String(), Version: f.Version, Component: f.Component, Board: f.BoardType,
		Status: string(f.Status), Size: f.Size, SHA256: f.Sha256}
}

func (r firmwareRow) String() string {
	return strings.Join([]string{r.ID, r.Version, r.Component, r.Board, r.Status, fmt.Sprint(r.Size), r.SHA256}, "\t")
}

func newFirmwareCmd() *cobra.Command {
	return group("firmware", "Upload, release, withdraw and list firmware", newFirmwareUploadCmd(),
		newFirmwareStatusCmd("release", "Release a draft: owners can then upgrade to it", (*firmware.Service).Release),
		newFirmwareStatusCmd("withdraw", "Withdraw a firmware: every offer and download stops", (*firmware.Service).Withdraw),
		newFirmwareListCmd())
}

func newFirmwareUploadCmd() *cobra.Command {
	o := &operator{}
	var key string
	var spec firmware.Spec
	var release bool
	cmd := o.tenantCommand("upload <file>", "Add a firmware as a draft; prints its id", cobra.ExactArgs(1),
		func(ctx context.Context, args []string) (err error) {
			p, err := o.store.Client(ctx).Product.Query().Where(entproduct.Key(key)).Only(ctx)
			if ent.IsNotFound(err) {
				return fmt.Errorf("there is no product %q", key)
			}
			if err != nil {
				return fmt.Errorf("find the product: %w", err)
			}
			lib, done, err := o.library(ctx)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, done()) }()
			in, err := os.Open(args[0])
			if err != nil {
				return err
			}
			defer in.Close()
			file, err := lib.Spool(in)
			if err != nil {
				return err
			}
			defer file.Close()
			spec.ProductID = p.ID
			f, err := lib.Upload(ctx, spec, file)
			if err != nil {
				return err
			}
			if release {
				if f, err = lib.Release(ctx, f.ID); err != nil {
					return err
				}
			}
			return o.print(f.ID.String(), firmwareRowOf(f))
		})
	flags := cmd.Flags()
	flags.StringVar(&key, "product", "", "key of the product")
	flags.StringVar(&spec.Version, "version", "", "version, dotted integers")
	flags.StringVar(&spec.Component, "component", "", "part of the firmware; empty for the main one")
	flags.StringVar(&spec.BoardType, "board", "", "board type; empty for every board")
	flags.StringVar(&spec.Kind, "kind", "", "esp (default) or binary")
	flags.StringVar(&spec.Chip, "chip", "", "chip an ESP image must be built for")
	flags.StringVar(&spec.ProjectName, "project", "", "project name an ESP image must carry")
	flags.StringVar(&spec.MinVersion, "min-version", "", "only devices that run this version or a newer one get it")
	flags.StringToStringVar(&spec.Notes, "notes", nil, "release notes by language, as --notes en=text")
	flags.BoolVar(&release, "release", false, "release it at once")
	_ = cmd.MarkFlagRequired("product")
	_ = cmd.MarkFlagRequired("version")
	return cmd
}

func newFirmwareStatusCmd(name, short string,
	change func(*firmware.Service, context.Context, uuid.UUID) (*ent.Firmware, error)) *cobra.Command {
	o := &operator{}
	return o.tenantCommand(name+" <id>", short, cobra.ExactArgs(1), func(ctx context.Context, args []string) (err error) {
		id, err := uuid.Parse(args[0])
		if err != nil {
			return fmt.Errorf("%q is not an id", args[0])
		}
		lib, done, err := o.library(ctx)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, done()) }()
		f, err := change(lib, ctx, id)
		if err != nil {
			return err
		}
		return o.print(f.ID.String(), firmwareRowOf(f))
	})
}

func newFirmwareListCmd() *cobra.Command {
	o := &operator{}
	return o.tenantCommand("list", "List firmware: id, version, component, board type, status, size, SHA-256",
		cobra.NoArgs, func(ctx context.Context, _ []string) error {
			found, err := o.store.Client(ctx).Firmware.Query().Order(ent.Asc(entfirmware.FieldID)).All(ctx)
			if err != nil {
				return fmt.Errorf("list the firmware: %w", err)
			}
			out := make([]firmwareRow, len(found))
			for i, f := range found {
				out[i] = firmwareRowOf(f)
			}
			return rows(o, out, firmwareRow.String)
		})
}
