package launcher

import (
	"fmt"
	"os"
	"strings"
)

const maintenanceAuthHelp = `kandev maintenance auth — host-local authentication maintenance

Usage:
  kandev maintenance auth prepare-sso --help
  kandev maintenance auth recover --help
`

const maintenanceAuthRecoveryHelp = `kandev maintenance auth recover — rotate one existing local credential

Usage:
  kandev maintenance auth recover --user-id <immutable-id> [--home-dir <path>]

The command requires the target account to have an existing eligible local
credential. It never creates an account or changes setup, roles, tenants,
bindings, or database admission. The new password is entered privately.

For PostgreSQL 16 or 18, stop Kandev writers and complete the command's
preflight before the DBA closes admission for only the target database from a
separate control database. The command verifies that gate and the target-wide
exclusion proof; it never changes ALLOW_CONNECTIONS or ends peer sessions.
The DBA must restore the recorded setting after verifying the recovery
outcome. On interruption or uncertain commit, keep admission closed and keep
Kandev stopped. Reprove isolation and inspect the operation ID and audit
record before any later recovery attempt. The command never retries or reopens.

Options:
  --user-id <id>   Existing immutable account ID to recover.
  --home-dir <path> Kandev home directory (default: $KANDEV_HOME_DIR or ~/.kandev).
  --recovery-user <name>  Separate PostgreSQL superuser for the maintenance window.
  --control-db <name>    Existing database on the same primary (default: postgres).
  --help, -h       Print this help.
`

const (
	maintenanceAuthUserIDFlag    = "--user-id"
	maintenanceAuthHomeDirFlag   = "--home-dir"
	maintenanceAuthRecoveryFlag  = "--recovery-user"
	maintenanceAuthControlDBFlag = "--control-db"
)

type maintenanceAuthRecoveryArgs struct {
	UserID       string
	HomeDir      string
	RecoveryUser string
	ControlDB    string
	ShowHelp     bool
}

func runMaintenanceAuth(argv []string) int {
	if len(argv) == 0 || argv[0] == flagHelp || argv[0] == "-h" {
		fmt.Print(maintenanceAuthHelp)
		return 0
	}
	if argv[0] == "prepare-sso" {
		args, err := parseMaintenanceAuthPrepareSSOArgs(argv[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
			return 2
		}
		if args.ShowHelp {
			fmt.Print(maintenanceAuthPrepareSSOHelp)
			return 0
		}
		return runMaintenanceAuthPrepareSSOCommand(args)
	}
	if argv[0] != "recover" {
		fmt.Fprintf(os.Stderr, "[kandev] unknown maintenance auth action %q\n", argv[0])
		return 2
	}
	args, err := parseMaintenanceAuthRecoveryArgs(argv[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "[kandev] "+err.Error())
		return 2
	}
	if args.ShowHelp {
		fmt.Print(maintenanceAuthRecoveryHelp)
		return 0
	}
	return runMaintenanceAuthRecoveryCommand(args)
}

func parseMaintenanceAuthRecoveryArgs(argv []string) (maintenanceAuthRecoveryArgs, error) {
	var out maintenanceAuthRecoveryArgs
	seen := make(map[string]bool)
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == flagHelp || arg == "-h" {
			out.ShowHelp = true
			return out, nil
		}
		name, value, hasValue := strings.Cut(arg, "=")
		if !isMaintenanceAuthRecoveryFlag(name) {
			return out, fmt.Errorf("unknown maintenance auth recover flag %q", arg)
		}
		if seen[name] {
			return out, fmt.Errorf("maintenance auth recover flag %q may be provided once", name)
		}
		seen[name] = true
		value, valueIndex, err := maintenanceAuthFlagValue(argv, i, name, value, hasValue)
		if err != nil {
			return out, err
		}
		i = valueIndex
		if err := assignMaintenanceAuthRecoveryArg(&out, name, value); err != nil {
			return out, err
		}
	}
	if out.UserID == "" {
		return out, fmt.Errorf("maintenance auth recover requires %s", maintenanceAuthUserIDFlag)
	}
	return out, nil
}

func isMaintenanceAuthRecoveryFlag(name string) bool {
	switch name {
	case maintenanceAuthUserIDFlag, maintenanceAuthHomeDirFlag, maintenanceAuthRecoveryFlag, maintenanceAuthControlDBFlag:
		return true
	default:
		return false
	}
}

func maintenanceAuthFlagValue(argv []string, index int, name, value string, hasValue bool) (string, int, error) {
	if !hasValue {
		if index+1 >= len(argv) || strings.HasPrefix(argv[index+1], "--") {
			return "", index, fmt.Errorf("maintenance auth recover flag %q requires a value", name)
		}
		index++
		value = argv[index]
	}
	if strings.TrimSpace(value) == "" {
		return "", index, fmt.Errorf("maintenance auth recover flag %q cannot be empty", name)
	}
	return value, index, nil
}

func assignMaintenanceAuthRecoveryArg(out *maintenanceAuthRecoveryArgs, name, value string) error {
	switch name {
	case maintenanceAuthUserIDFlag:
		if strings.TrimSpace(value) != value || len(value) > 128 {
			return fmt.Errorf("maintenance auth recover %s must be an unpadded ID of at most 128 bytes", maintenanceAuthUserIDFlag)
		}
		out.UserID = value
	case maintenanceAuthHomeDirFlag:
		out.HomeDir = value
	case maintenanceAuthRecoveryFlag:
		out.RecoveryUser = value
	case maintenanceAuthControlDBFlag:
		out.ControlDB = value
	}
	return nil
}
