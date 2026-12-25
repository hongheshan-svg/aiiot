package main

// Console accounts from the command line, above all the first platform
// administrator of a new installation.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/hongheshan-svg/aiiot/internal/iam"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/adminuser"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

func newAccountCmd() *cobra.Command {
	o := &operator{}
	var username, role, email, passwordEnv string
	var passwordStdin bool
	var create *cobra.Command
	create = o.command("create", "Create a console account; prints its id", cobra.NoArgs, true,
		func(ctx context.Context, _ []string) error {
			var password string
			switch {
			case (passwordEnv != "") == passwordStdin:
				return errors.New("give exactly one of --password-env and --password-stdin")
			case passwordEnv != "":
				if password = os.Getenv(passwordEnv); password == "" {
					return fmt.Errorf("--password-env: the variable %s is empty", passwordEnv)
				}
			default:
				b, err := io.ReadAll(io.LimitReader(create.InOrStdin(), maxSecret))
				if err != nil {
					return fmt.Errorf("read the password: %w", err)
				}
				// Only the line end: a password may begin or end with a space.
				if password = strings.TrimRight(string(b), "\r\n"); password == "" {
					return errors.New("--password-stdin: standard input is empty")
				}
			}
			r := iam.Role(role)
			if adminuser.RoleValidator(r) != nil {
				return fmt.Errorf("--role: platform_admin, tenant_admin, operator or viewer, not %q", role)
			}
			if r == iam.PlatformAdmin {
				if o.tenant != "" {
					return errors.New("a platform administrator has no tenant: leave out --tenant")
				}
				ctx = tenancy.Bypass(ctx, tenancy.Background)
			} else {
				var err error
				if ctx, err = o.bind(ctx); err != nil {
					return err
				}
			}
			accounts, err := o.accounts()
			if err != nil {
				return err
			}
			a, err := accounts.CreateAccount(ctx, iam.System, iam.NewAccount{Username: username, Password: password, Role: r, Email: email})
			if err != nil {
				return accountError(err)
			}
			return o.print(a.ID.String(), map[string]any{"account_id": a.ID, "username": a.Username, "role": a.Role, "tenant_id": a.TenantID})
		})
	f := create.Flags()
	f.StringVar(&username, "username", "", "name to sign in with, lower-case, unique across tenants")
	f.StringVar(&role, "role", "", "platform_admin, tenant_admin, operator or viewer")
	f.StringVar(&email, "email", "", "email address (optional)")
	f.StringVar(&o.tenant, "tenant", "", "slug or id of the tenant; not for platform_admin, optional while there is only one")
	f.StringVar(&passwordEnv, "password-env", "", "read the password from this environment variable")
	f.BoolVar(&passwordStdin, "password-stdin", false, "read the password from standard input")
	mustSet(create, "username", "role")
	return group("account", "Manage console accounts", create)
}

// accounts is the account service of an operator command: creating an account
// needs no key-value store.
func (o *operator) accounts() (*iam.Service, error) {
	secret, err := o.cfg.Security.JWTSecretBytes()
	if err != nil {
		return nil, err
	}
	return iam.New(iam.Options{Store: o.store, Secret: secret, Log: slog.New(slog.DiscardHandler)})
}

func accountError(err error) error {
	var invalid *iam.Invalid
	switch {
	case errors.As(err, &invalid):
		return fmt.Errorf("--%s: %s (user names: 3 to 64 of a-z, 0-9, '.', '_', '-', '@'; passwords: %d to %d characters)",
			invalid.Field, strings.ReplaceAll(invalid.Reason, "_", " "), iam.MinConsolePassword, iam.MaxConsolePassword)
	case errors.Is(err, iam.ErrUsernameTaken):
		return errors.New("create the account: the user name is already taken")
	case errors.Is(err, iam.ErrAccountEmailTaken):
		return errors.New("create the account: the email address is already in use")
	}
	return err
}
