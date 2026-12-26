package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/api"
	"github.com/hongheshan-svg/aiiot/internal/app"
	"github.com/hongheshan-svg/aiiot/internal/gateway"
	"github.com/hongheshan-svg/aiiot/internal/gateway/downlink"
	"github.com/hongheshan-svg/aiiot/internal/httpserver"
	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/clockwatch"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/product"
	"github.com/hongheshan-svg/aiiot/internal/version"
	"github.com/hongheshan-svg/aiiot/internal/worker"
)

const configUsage = "path of the YAML config file; without it only defaults and AIIOT_* variables apply"

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "aiiotd",
		Short:         "AIIoT platform server",
		SilenceUsage:  true,
		SilenceErrors: true, // main prints them
	}
	root.AddCommand(newServeCmd(), newVersionCmd(), newConfigCmd(), newSetupCmd(), newTenantCmd(), newProductCmd(),
		newAgentCmd(), newVoiceCmd(), newCredentialCmd(), newGroupCmd(), newDeviceCmd(),
		newAlarmRuleCmd(), newAlarmCmd(), newAccountCmd(), newFirmwareCmd())
	return root
}

func newServeCmd() *cobra.Command {
	var path string
	var roles []string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run a node",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var opts []config.Option
			if cmd.Flags().Changed("roles") {
				opts = append(opts, config.WithRoles(roles))
			}
			cfg, err := config.Load(path, opts...)
			if err != nil {
				return err
			}
			return serve(cmd.Context(), cfg)
		},
	}
	cmd.Flags().StringVar(&path, "config", "", configUsage)
	cmd.Flags().StringSliceVar(&roles, "roles", nil, "roles to run, overriding the config: all, or a list of gateway, api, worker")
	return cmd
}

func serve(ctx context.Context, cfg *config.Config) (err error) {
	if err := cfg.Prepare(); err != nil {
		return err
	}
	inf, err := infra.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, inf.Close()) }()
	slog.SetDefault(inf.Log)
	// The demo build is for trying things out against local servers.
	blocked, err := cfg.Voice.BlockedVendorPrefixes()
	if err != nil {
		return fmt.Errorf("voice.blocked_vendor_networks: %w", err)
	}
	egress.SetPolicy(egress.Options{
		AllowPrivate:    cfg.Voice.AllowPrivateVendorAddresses || demo != nil,
		BlockedNetworks: blocked,
		ExtraPorts:      cfg.Voice.ExtraVendorPorts,
	})
	inf.Log.Info("starting aiiotd", "version", version.Version, "commit", version.Commit, "config", cfg)
	if demo != nil {
		inf.Log.Warn("demo build: it has fake vendors and must not be used in production")
	}
	return runNode(ctx, inf)
}

// runNode runs the configured roles on an opened infrastructure until shutdown.
func runNode(ctx context.Context, inf *infra.Infra) error {
	metrics := httpserver.NewMetrics()
	srv, err := httpserver.New(inf)
	if err != nil {
		return err
	}
	apiOptions, err := appAPIOptions(inf)
	if err != nil {
		return err
	}
	// As serve has told the egress guard: the demo build allows private ones.
	apiOptions = append(apiOptions, api.WithPublicVendorAddressesOnly(
		!inf.Config.Voice.AllowPrivateVendorAddresses && demo == nil), api.WithUpgrades(upgradeSupport(inf)))
	roles := app.RoleRegistry{
		config.RoleGateway: gateway.New,
		config.RoleAPI:     api.NewWith(apiOptions...),
		config.RoleWorker:  worker.NewWith(openSecrets(inf), cloneVendors(inf)),
	}
	components, err := roles.Build(inf.Config.Roles, app.Host{
		Infra:   inf,
		Router:  srv.Router(),
		API:     srv.API(),
		Metrics: metrics,

		Downlink:      downlink.NewClient(inf.Bus, downlink.WithStore(inf.Store)),
		Holdings:      &app.Holdings{},
		DevicePlugins: product.NewPlugins(product.Checker{Config: inf.Config, Store: inf.Store, Log: inf.Log}),
	})
	if err != nil {
		return err
	}
	clocks, err := clockwatch.New(inf.Bus, metrics, clockwatch.Options{Node: inf.Config.Node.ID, Log: inf.Log})
	if err != nil {
		return err
	}
	inf.AddWarning(clocks.Warning)
	components = slices.Insert(components, 0, app.Component(clocks))
	// Last to start and first to stop, so requests only arrive while roles run.
	// The announcement stops before even that, while all still works.
	components = append(components, srv, httpserver.NewAnnouncement(inf, inf.Config.Shutdown.Announce))
	if inf.Config.Ops.Listen != "" {
		// The other way round, so probes and metrics cover start and shutdown.
		components = slices.Insert(components, 0, app.Component(httpserver.NewOps(inf, metrics)))
	}
	return app.New(inf.Log, app.DefaultShutdownTimeout+inf.Config.Shutdown.Total(), components...).Run(ctx)
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			build := ""
			if demo != nil {
				build = " demo build"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "aiiotd %s (commit %s, built %s)%s\n", version.Version, version.Commit, version.Date, build)
		},
	}
}

func newConfigCmd() *cobra.Command {
	var path string
	check := &cobra.Command{
		Use:   "check",
		Short: "Validate the configuration and print it with secrets redacted",
		Long:  "Validate the configuration and print it with secrets redacted. Nothing is written to disk.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load(path)
			if err != nil {
				return err
			}
			out, err := cfg.RedactedYAML()
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			fmt.Fprintln(w, "# configuration is valid")
			if cfg.Node.ID == "" || cfg.Security.MasterKey == "" || cfg.Security.JWTSecret == "" {
				fmt.Fprintln(w, "# an empty node.id or security value is filled in by serve (standalone reuses the ones under data_dir)")
			}
			_, err = w.Write(out)
			return err
		},
	}
	check.Flags().StringVar(&path, "config", "", configUsage)
	cmd := &cobra.Command{Use: "config", Short: "Work with the configuration"}
	cmd.AddCommand(check)
	return cmd
}
