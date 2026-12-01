//go:build linux

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/jackc/pgx/v5"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/runtimeflags"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestAuthRecoverPasswordLauncher(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "kandev")
	build := exec.CommandContext(t.Context(), "go", "build", "-tags", "fts5", "-o", binary, ".")
	out, err := build.CombinedOutput()
	require.NoError(t, err, "%s", out)
	t.Run("SQLite", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "data.sqlite")
		conn, err := db.OpenSQLite(path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		verifyAuthRecovery(t, binary, sqlx.NewDb(conn, "sqlite3"), []string{
			"KANDEV_DATABASE_DRIVER=sqlite", "KANDEV_DATABASE_PATH=" + path,
		})
	})
	t.Run("PostgreSQL", func(t *testing.T) {
		dsn := testutil.PostgresDSNFromEnv(t)
		conn := testutil.OpenIsolatedPostgres(t, dsn)
		cfg, err := pgx.ParseConfig(dsn)
		require.NoError(t, err)
		var schema string
		require.NoError(t, conn.Get(&schema, "SELECT current_schema()"))
		verifyAuthRecovery(t, binary, conn, []string{
			"KANDEV_DATABASE_DRIVER=postgres", "KANDEV_DATABASE_HOST=" + cfg.Host,
			fmt.Sprintf("KANDEV_DATABASE_PORT=%d", cfg.Port), "KANDEV_DATABASE_USER=" + cfg.User,
			"KANDEV_DATABASE_DBNAME=" + cfg.Database, "KANDEV_DATABASE_PASSWORD=" + cfg.Password,
			"KANDEV_DATABASE_SSLMODE=disable", "PGOPTIONS=-c search_path=" + schema,
		})
	})
}

func verifyAuthRecovery(t *testing.T, binary string, conn *sqlx.DB, dbEnv []string) {
	t.Helper()
	_, err := runtimeflags.NewSQLiteStore(conn, conn)
	require.NoError(t, err)
	users, cleanup, err := userstore.Provide(conn, conn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	st, err := authstore.New(conn, conn)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Features.Auth, cfg.Auth.SessionTTLHours = true, 720
	svc, err := auth.NewService(t.Context(), auth.Deps{Cfg: cfg, Store: st, Users: users})
	require.NoError(t, err)
	account, token, err := svc.Setup(t.Context(), "recovery@example.test", "old-password-123", "Recovery authority", "recovery fixture", "")
	require.NoError(t, err)
	result, err := conn.Exec(conn.Rebind(`DELETE FROM auth_identities WHERE user_id = ?`), account.ID)
	require.NoError(t, err)
	removed, err := result.RowsAffected()
	require.NoError(t, err)
	require.EqualValues(t, 1, removed)

	env := append([]string{"HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH"), "KANDEV_FEATURES_AUTH=true"}, dbEnv...)
	const password = "recovered-password-123"
	runAuthRecoveryTerminal(t, binary, env, account.ID, password)
	_, err = st.GetSessionByTokenHash(t.Context(), auth.HashToken(token))
	require.ErrorIs(t, err, authstore.ErrNotFound)
	got, fresh, err := svc.Login(t.Context(), account.Email, password, "recovery fixture", "")
	require.NoError(t, err)
	require.NotEmpty(t, fresh)
	require.Equal(t, account.ID, got.ID)
	require.Equal(t, usermodels.RoleAdmin, got.Role)
	require.Equal(t, account.IsOperator, got.IsOperator)
	var userCount int
	require.NoError(t, conn.Get(&userCount, `SELECT COUNT(*) FROM users`))
	require.EqualValues(t, 1, userCount)
	complete, err := st.SetupCompleted(t.Context())
	require.NoError(t, err)
	require.True(t, complete)
}

func runAuthRecoveryTerminal(t *testing.T, binary string, env []string, accountID, password string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "auth", "recover-password", "--user-id", accountID)
	cmd.Env = env
	terminal, err := pty.Start(cmd)
	require.NoError(t, err)
	t.Cleanup(func() { _ = terminal.Close() })
	type terminalOutput struct {
		output string
		err    error
	}
	done := make(chan terminalOutput, 1)
	go func() {
		out, err := io.ReadAll(terminal)
		done <- terminalOutput{output: string(out), err: err}
	}()
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-wait:
			out := <-done
			t.Fatalf("launcher exited before requesting a hidden password: %v: %s (%v)", err, out.output, out.err)
		case <-ctx.Done():
			t.Fatal("launcher did not request a hidden password")
		case <-ticker.C:
			attr, err := unix.IoctlGetTermios(int(terminal.Fd()), unix.TCGETS)
			if err != nil || attr.Lflag&unix.ECHO != 0 {
				continue
			}
			_, err = io.WriteString(terminal, password+"\n")
			require.NoError(t, err)
			require.NoError(t, <-wait, "launcher failed to recover the credential")
			out := <-done
			for line := range strings.SplitSeq(out.output, "\n") {
				if strings.Contains(line, password) {
					t.Fatal("launcher echoed the password")
				}
			}
			require.Contains(t, out.output, "Password reset")
			return
		}
	}
}
