package backendapp

import (
	"context"
	"crypto/sha256"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/testutil"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSQLiteSSOCutover(t *testing.T) { exerciseSSOCutover(t, "") }

func TestPostgresSSOCutover(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	exerciseSSOCutover(t, dsn)
	t.Run("OfflineSchemaMismatch", func(t *testing.T) {
		f := newStartupCutoverFixture(t, dsn)
		f.inspect("not_committed")
		_, err := f.start(t.Context())
		require.NoError(t, err)
		f.inspect("committed")
		_, err = f.conn.Exec(`CREATE SCHEMA ` + f.schema + `_wrong`)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = f.conn.Exec(`DROP SCHEMA ` + f.schema + `_wrong`) })
		f.inspectPostgres("unknown", f.schema+"_missing")
		f.inspectPostgres("unknown", f.schema+"_wrong")
	})
}

func exerciseSSOCutover(t *testing.T, dsn string) {
	t.Helper()
	cases := []struct {
		name string
		run  func(*startupCutoverFixture)
	}{
		{"FreshDatabase", func(f *startupCutoverFixture) { f.checkStartup(false) }},
		{"InitializedDatabase", func(f *startupCutoverFixture) { f.checkStartup(true) }},
		{"MigrationRollback", (*startupCutoverFixture).checkRollback},
		{"PostCommitStartupFailure", (*startupCutoverFixture).checkStartupFailure},
		{"RepeatStartup", (*startupCutoverFixture).checkRetry},
		{"ProtectedRestore", (*startupCutoverFixture).checkSnapshotRestore},
		{"OfflineUnknownTarget", (*startupCutoverFixture).checkWrongTarget},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { tc.run(newStartupCutoverFixture(t, dsn)) })
	}
}

type startupCutoverFixture struct {
	t          *testing.T
	conn       *sqlx.DB
	repos      Repositories
	log        *logger.Logger
	logs       *observer.ObservedLogs
	path       string
	database   string
	login      string
	role       string
	schema     string
	pgEnv      []string
	diagnostic string
}

func newStartupCutoverFixture(t *testing.T, dsn string) *startupCutoverFixture {
	t.Helper()
	core, logs := observer.New(zap.InfoLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	t.Cleanup(func() { _ = log.Close() })
	f := &startupCutoverFixture{t: t, log: log, logs: logs}
	f.diagnostic, err = filepath.Abs("../../../../scripts/sso-cutover-status")
	require.NoError(t, err)
	if dsn == "" {
		requireCutoverTools(t, "sqlite3", "jq")
		f.path = filepath.Join(t.TempDir(), "auth.sqlite")
		f.openSQLite()
	} else {
		requireCutoverTools(t, "psql", "pg_dump", "pg_restore")
		f.openPostgres(dsn)
	}
	f.initializeRepositories()
	return f
}

func requireCutoverTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("cutover rehearsal requires %s: %v", tool, err)
		}
	}
}

func (f *startupCutoverFixture) openSQLite() {
	f.t.Helper()
	conn, err := sqlx.Open("sqlite3", f.path)
	require.NoError(f.t, err)
	conn.SetMaxOpenConns(1)
	f.t.Cleanup(func() { _ = conn.Close() })
	f.conn = conn
}

func (f *startupCutoverFixture) openPostgres(dsn string) {
	f.t.Helper()
	f.conn = testutil.OpenIsolatedPostgres(f.t, dsn)
	require.NoError(f.t, f.conn.QueryRow(`SELECT current_database(), session_user, current_user, current_schema()`).
		Scan(&f.database, &f.login, &f.role, &f.schema))
	require.NotEqual(f.t, "public", f.schema)
	cfg, err := pgx.ParseConfig(dsn)
	require.NoError(f.t, err)
	f.pgEnv = []string{
		"PGHOST=" + cfg.Host, "PGHOSTADDR=", "PGPORT=" + strconv.Itoa(int(cfg.Port)),
		"PGDATABASE=" + f.database, "PGUSER=" + f.login, "PGPASSWORD=" + cfg.Password,
	}
	if cfg.TLSConfig == nil {
		f.pgEnv = append(f.pgEnv, "PGSSLMODE=disable")
	}
}

func (f *startupCutoverFixture) initializeRepositories() {
	f.t.Helper()
	users, closeUsers, err := userstore.Provide(f.conn, f.conn)
	require.NoError(f.t, err)
	f.t.Cleanup(func() { _ = closeUsers() })
	f.repos.UserAccounts = users
	f.repos.Auth, err = authstore.New(f.conn, f.conn)
	require.NoError(f.t, err)
}

func (f *startupCutoverFixture) start(ctx context.Context) (*auth.Service, error) {
	cfg := &config.Config{Features: config.FeaturesConfig{Auth: true}}
	return provideAuthService(ctx, cfg, db.NewPool(f.conn, f.conn), &f.repos, f.log)
}

func (f *startupCutoverFixture) checkStartup(initialized bool) {
	f.t.Helper()
	if initialized {
		f.seedLegacyLogin()
	}
	f.inspect("not_committed")
	svc, err := f.start(f.t.Context())
	require.NoError(f.t, err)
	f.inspect("committed")
	require.Equal(f.t, 1, f.logs.FilterMessage("sso_cutover=committed").Len())
	if !initialized {
		require.Equal(f.t, auth.ModeSetup, svc.Mode())
		return
	}
	require.Equal(f.t, auth.ModeEnabled, svc.Mode())
	f.checkLegacyRecords(false)
}

func (f *startupCutoverFixture) seedLegacyLogin() {
	f.t.Helper()
	ctx := f.t.Context()
	const id = userstore.DefaultUserID
	_, err := f.conn.Exec(f.conn.Rebind(`UPDATE users SET status = ? WHERE id = ?`), "disabled", id)
	require.NoError(f.t, err)
	require.NoError(f.t, f.repos.Auth.CreateIdentity(ctx, &authstore.LoginIdentity{
		UserID: id, Provider: authstore.ProviderLocal, Subject: id, PasswordHash: "legacy-test-password-hash",
	}))
	require.NoError(f.t, f.repos.Auth.CreateIdentity(ctx, &authstore.LoginIdentity{
		UserID: id, Provider: "legacy-test-provider", Subject: "known-subject",
	}))
	require.NoError(f.t, f.repos.Auth.CreateAPIToken(ctx, &authstore.APIToken{
		UserID: id, Name: "retained PAT", Prefix: "test", TokenHash: "legacy-test-token",
	}))
	f.seedLegacySession("legacy-test-session")
}

func (f *startupCutoverFixture) seedLegacySession(hash string) {
	f.t.Helper()
	require.NoError(f.t, f.repos.Auth.CreateSession(f.t.Context(), &authstore.Session{
		UserID: userstore.DefaultUserID, TokenHash: hash, ExpiresAt: time.Now().Add(time.Hour),
	}))
}

func (f *startupCutoverFixture) checkLegacyRecords(sessionRetained bool) {
	f.t.Helper()
	ctx := f.t.Context()
	st := f.repos.Auth
	complete, err := st.SetupCompleted(ctx)
	require.NoError(f.t, err)
	require.Equal(f.t, !sessionRetained, complete)
	_, err = st.GetAPITokenByHash(ctx, "legacy-test-token")
	require.NoError(f.t, err)
	_, err = st.GetIdentityByProviderSubject(ctx, "legacy-test-provider", "known-subject")
	require.NoError(f.t, err)
	_, err = st.GetSessionByTokenHash(ctx, "legacy-test-session")
	if sessionRetained {
		require.NoError(f.t, err)
	} else {
		require.ErrorIs(f.t, err, authstore.ErrNotFound)
	}
}

func (f *startupCutoverFixture) checkRollback() {
	f.t.Helper()
	f.seedLegacyLogin()
	_, err := f.conn.Exec(`CREATE VIEW auth_sso_v2_cutover_completed AS SELECT 1 AS id`)
	require.NoError(f.t, err)
	f.inspect("not_committed")
	_, err = f.start(f.t.Context())
	require.Error(f.t, err)
	f.inspect("not_committed")
	f.checkLegacyRecords(true)
	require.Zero(f.t, f.logs.FilterMessage("sso_cutover=committed").Len())
}

func (f *startupCutoverFixture) checkStartupFailure() {
	f.t.Helper()
	f.seedLegacyLogin()
	f.inspect("not_committed")
	f.waitForCommittedBeforeStartupFailure()
	f.checkLegacyRecords(false)
}

func (f *startupCutoverFixture) checkRetry() {
	f.t.Helper()
	f.checkStartup(true)
	f.seedLegacySession("retained-after-cutover")
	f.waitForCommittedBeforeStartupFailure()
	_, err := f.repos.Auth.GetSessionByTokenHash(f.t.Context(), "retained-after-cutover")
	require.NoError(f.t, err)
}

func (f *startupCutoverFixture) waitForCommittedBeforeStartupFailure() {
	f.t.Helper()
	cfg := &config.Config{}
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", freePort(f.t)
	ctx, cancel := context.WithCancel(f.t.Context())
	defer cancel()
	atNextStep, release, done := make(chan error, 1), make(chan struct{}), make(chan bool, 1)
	previous := f.logs.FilterMessage("sso_cutover=committed").Len()
	go func() {
		done <- runWithBootstrap(ctx, cfg, f.log, func(ctx context.Context) bool {
			_, err := f.start(ctx)
			atNextStep <- err
			select {
			case <-release:
			case <-ctx.Done():
			}
			return false
		})
	}()
	select {
	case err := <-atNextStep:
		require.NoError(f.t, err)
	case <-done:
		f.t.Fatal("bootstrap never reached the step after cutover")
	case <-time.After(5 * time.Second):
		f.t.Fatal("waiting for startup cutover step timed out")
	}
	require.Equal(f.t, previous+1, f.logs.FilterMessage("sso_cutover=committed").Len())
	f.inspect("committed")
	code, _, err := getJSON(cfg.Server.Host, cfg.Server.Port, "/ready")
	require.NoError(f.t, err)
	require.Equal(f.t, http.StatusServiceUnavailable, code)
	close(release)
	require.False(f.t, <-done)
}

func (f *startupCutoverFixture) checkSnapshotRestore() {
	f.t.Helper()
	f.seedLegacyLogin()
	f.inspect("not_committed")
	path := filepath.Join(f.t.TempDir(), "protected-pre-upgrade.snapshot")
	if f.path != "" {
		require.NoError(f.t, db.BackupSQLite(f.t.Context(), f.conn.DB, path))
	} else {
		f.mustRunPostgres("pg_dump", "-w", "--format=custom", "--schema", f.schema, "--file", path)
	}
	require.NoError(f.t, os.Chmod(path, 0o400))
	snapshot, err := os.ReadFile(path)
	require.NoError(f.t, err)
	digest := sha256.Sum256(snapshot)
	_, err = f.start(f.t.Context())
	require.NoError(f.t, err)
	f.inspect("committed")
	if f.path != "" {
		require.NoError(f.t, f.conn.Close())
		require.NoError(f.t, os.WriteFile(f.path, snapshot, 0o600))
		f.openSQLite()
		f.initializeRepositories()
	} else {
		_, err := f.conn.Exec(`DROP SCHEMA ` + f.schema + ` CASCADE`)
		require.NoError(f.t, err)
		f.mustRunPostgres("pg_restore", "-w", "--exit-on-error", "--no-owner", "--no-privileges", "-d", f.database, path)
	}
	current, err := os.ReadFile(path)
	require.NoError(f.t, err)
	require.Equal(f.t, digest, sha256.Sum256(current))
	f.inspect("not_committed")
	f.checkLegacyRecords(true)
}

func (f *startupCutoverFixture) checkWrongTarget() {
	f.t.Helper()
	if f.path != "" {
		other := filepath.Join(f.t.TempDir(), "different.sqlite")
		require.NoError(f.t, db.BackupSQLite(f.t.Context(), f.conn.DB, other))
		f.expectDiagnostic("unknown", exec.CommandContext(f.t.Context(), f.diagnostic, "sqlite", other, f.path))
		f.expectDiagnostic("unknown", exec.CommandContext(f.t.Context(), f.diagnostic, "sqlite", f.path+".missing", f.path))
		return
	}
	f.expectDiagnostic("unknown", f.postgresCommand(f.schema, f.diagnostic, "postgres", "--server-target-verified", f.database+"_wrong", f.login, f.role, f.schema))
	f.expectDiagnostic("unknown", f.postgresCommand(f.schema, f.diagnostic, "postgres", "--server-target-verified", f.database, f.login, f.role+"_wrong", f.schema))
}

func (f *startupCutoverFixture) inspect(want string) {
	f.t.Helper()
	if f.path != "" {
		f.expectDiagnostic(want, exec.CommandContext(f.t.Context(), f.diagnostic, "sqlite", f.path, f.path))
	} else {
		f.inspectPostgres(want, f.schema)
	}
}

func (f *startupCutoverFixture) inspectPostgres(want, actualSchema string) {
	f.t.Helper()
	f.expectDiagnostic(want, f.postgresCommand(actualSchema, f.diagnostic, "postgres", "--server-target-verified", f.database, f.login, f.role, f.schema))
}

func (f *startupCutoverFixture) expectDiagnostic(want string, cmd *exec.Cmd) {
	f.t.Helper()
	out, err := cmd.CombinedOutput()
	require.Equal(f.t, want, strings.TrimSpace(string(out)))
	if want == "unknown" {
		var exit *exec.ExitError
		require.ErrorAs(f.t, err, &exit)
		require.Equal(f.t, 2, exit.ExitCode())
	} else {
		require.NoError(f.t, err)
	}
}

func (f *startupCutoverFixture) postgresCommand(schema, executable string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(f.t.Context(), executable, args...)
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "PGSERVICE=") })
	cmd.Env = append(cmd.Env, f.pgEnv...)
	cmd.Env = append(cmd.Env, "PGOPTIONS=-c search_path="+schema)
	return cmd
}

func (f *startupCutoverFixture) mustRunPostgres(executable string, args ...string) {
	f.t.Helper()
	out, err := f.postgresCommand(f.schema, executable, args...).CombinedOutput()
	require.NoError(f.t, err, "%s", out)
}
