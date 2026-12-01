package launcher

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"golang.org/x/term"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/backendapp/ownershiplock"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/runtimeflags"
)

const authRecoveryUsage = "kandev auth recover-password --user-id ID"

func runAuthRecovery(args []string) int {
	if len(args) == 0 || (len(args) == 1 && (args[0] == flagHelp || args[0] == "-h")) {
		fmt.Println(authRecoveryUsage)
		return 0
	}
	if len(args) != 3 || args[0] != "recover-password" || args[1] != "--user-id" || strings.TrimSpace(args[2]) == "" {
		fmt.Fprintln(os.Stderr, "Usage:", authRecoveryUsage)
		return 2
	}
	if err := recoverPasswordOffline(args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "[kandev]", err)
		return 1
	}
	fmt.Println("Password reset; existing browser sessions revoked. Restart with KANDEV_AUTH_LOCAL_LOGIN=all for deliberate recovery.")
	return 0
}

func recoverPasswordOffline(userID string) error {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return fmt.Errorf("password recovery requires an interactive terminal")
	}
	cfg, err := loadBootstrapConfig()
	if err != nil {
		return err
	}
	path := resolveDatabasePathForConfig(cfg)
	if cfg.Database.Driver != "postgres" {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("password recovery requires an existing SQLite database")
		}
	}
	targets, err := ownershiplock.Targets(resolveHomeDirForConfig(cfg), cfg.Database.Driver, path)
	if err != nil {
		return err
	}
	owner, err := ownershiplock.Acquire(targets)
	if err != nil {
		return fmt.Errorf("stop the backend before recovering a password: %w", err)
	}
	defer func() { _ = owner.Close() }()
	return writeRecoveryPassword(cfg, path, userID, fd)
}

func writeRecoveryPassword(cfg *config.Config, path, userID string, fd int) error {
	writer, err := openRecoveryDB(cfg, path)
	if err != nil {
		return fmt.Errorf("open existing database: %w", err)
	}
	defer func() { _ = writer.Close() }()
	fmt.Fprint(os.Stderr, "New password: ")
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}
	defer clear(password)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tenancy, err := runtimeflags.RecoveryUsesTenancy(ctx, writer, runtimeflags.OptionsFromConfig(cfg))
	if err != nil {
		return fmt.Errorf("resolve recovery authority: %w", err)
	}
	return auth.RecoverPassword(ctx, writer, tenancy, userID, string(password))
}

func openRecoveryDB(cfg *config.Config, path string) (*sqlx.DB, error) {
	switch cfg.Database.Driver {
	case "postgres":
		conn, err := db.OpenPostgres(cfg.Database.DSN(), 1, 0)
		if err != nil {
			return nil, err
		}
		return sqlx.NewDb(conn, "pgx"), nil
	case "", "sqlite":
		conn, err := db.OpenExistingSQLite(path)
		if err != nil {
			return nil, err
		}
		return sqlx.NewDb(conn, "sqlite3"), nil
	default:
		return nil, fmt.Errorf("unsupported database driver %q", cfg.Database.Driver)
	}
}
