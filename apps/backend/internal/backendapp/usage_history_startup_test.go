package backendapp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/analytics/models"
	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/usagehistory"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/profiles"
	"github.com/kandev/kandev/internal/runtimeflags"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

const (
	usageStartupChildEnv   = "KANDEV_USAGE_STARTUP_CHILD"
	usageStartupResultEnv  = "KANDEV_USAGE_STARTUP_RESULT"
	usageStartupFeatureKey = "features.usageHistory"
	usageStartupFeatureEnv = "KANDEV_FEATURES_USAGE_HISTORY"
)

type usageStartupObservation struct {
	Effective       bool                                     `json:"effective"`
	Source          string                                   `json:"source"`
	EnvLocked       bool                                     `json:"env_locked"`
	RequiresRestart bool                                     `json:"requires_restart"`
	DefaultValue    bool                                     `json:"default_value"`
	OverrideValue   *bool                                    `json:"override_value"`
	Worker          bool                                     `json:"worker"`
	NativeEvents    int                                      `json:"native_events"`
	Bindings        int                                      `json:"bindings"`
	NativeBuckets   int                                      `json:"native_buckets"`
	CursorComplete  bool                                     `json:"cursor_complete"`
	Error           string                                   `json:"error,omitempty"`
	ErrorPhase      string                                   `json:"error_phase,omitempty"`
	ErrorDetail     map[string]any                           `json:"error_detail,omitempty"`
	Observed        *usageStartupObservation                 `json:"observed,omitempty"`
	Flags           map[string]runtimeflags.RuntimeFlagState `json:"flags,omitempty"`
}

type usageStartupEngine struct {
	name     string
	postgres bool
	home     string
	db       config.DatabaseConfig
}

func usageStartupDatabaseConfig(t *testing.T, postgres bool) (home string, database config.DatabaseConfig) {
	t.Helper()
	home = t.TempDir()
	if !postgres {
		return home, config.DatabaseConfig{Driver: "sqlite"}
	}
	dsn := testutil.PostgresDSNFromEnv(t)
	info, err := parsePostgresConnInfo(dsn)
	require.NoError(t, err)
	admin := openPostgresAdmin(t, dsn)
	dbName := "kandev_startup_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec("CREATE DATABASE " + dbName)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec("DROP DATABASE IF EXISTS " + dbName + " WITH (FORCE)")
	})
	return home, config.DatabaseConfig{
		Driver: "postgres", Host: info.Host, Port: info.Port, User: info.User,
		Password: info.Password, DBName: dbName, SSLMode: info.SSLMode, MaxConns: 5, MinConns: 1,
	}
}

func newUsageStartupEngine(t *testing.T, postgres bool) *usageStartupEngine {
	t.Helper()
	home, database := usageStartupDatabaseConfig(t, postgres)
	name := "sqlite"
	if postgres {
		name = "postgres"
	}
	return &usageStartupEngine{name: name, postgres: postgres, home: home, db: database}
}

func (e *usageStartupEngine) freshConfig(configured *bool) *config.Config {
	cfg := &config.Config{HomeDir: e.home, Database: e.db}
	if configured != nil {
		cfg.Features.UsageHistory = *configured
	}
	return cfg
}

func (e *usageStartupEngine) configYAML(t *testing.T, configured *bool) string {
	var b strings.Builder
	b.WriteString("database:\n")
	if e.postgres {
		b.WriteString("  driver: postgres\n")
		fmt.Fprintf(&b, "  host: %s\n  port: %d\n  user: %s\n  password: %q\n  dbName: %s\n  sslMode: %s\n  maxConns: 5\n  minConns: 1\n",
			e.db.Host, e.db.Port, e.db.User, e.db.Password, e.db.DBName, e.db.SSLMode)
	} else {
		b.WriteString("  driver: sqlite\n")
	}
	if configured != nil {
		b.WriteString("features:\n  usage_history: ")
		if *configured {
			b.WriteString("true\n")
		} else {
			b.WriteString("false\n")
		}
	}
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		panic(err)
	}
	return path
}

func scrubUsageStartupEnvironment(t *testing.T) {
	t.Helper()
	names := []string{
		"KANDEV_E2E_MOCK", "KANDEV_DEBUG_DEV_MODE", "KANDEV_HOME_DIR",
		"KANDEV_INTERNAL_CONFIG_FILE", "KANDEV_INTERNAL_CONFIG_HOME_FILE",
		usageStartupChildEnv, usageStartupResultEnv,
	}
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, "KANDEV_FEATURES_") {
			names = append(names, name)
		}
	}
	for _, name := range names {
		previous, had := os.LookupEnv(name)
		require.NoError(t, os.Unsetenv(name))
		t.Cleanup(func() {
			if had {
				_ = os.Setenv(name, previous)
			} else {
				_ = os.Unsetenv(name)
			}
		})
	}
}

func waitUsageStartupBackupBoundary() {
	now := time.Now()
	next := now.Truncate(time.Second).Add(time.Second)
	time.Sleep(time.Until(next) + 10*time.Millisecond)
}

func bootUsageStartupRepositories(t *testing.T, ctx context.Context, cfg *config.Config) (*db.Pool, *Repositories, func()) {
	t.Helper()
	waitUsageStartupBackupBoundary()
	return bootUsageRepositories(t, ctx, cfg)
}

func usageStartupChildEnvironment(profile string, explicit *bool, home, confPath, resultPath string) []string {
	var env []string
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, "KANDEV_") {
			continue
		}
		env = append(env, pair)
	}
	env = append(env,
		usageStartupChildEnv+"=1",
		usageStartupResultEnv+"="+resultPath,
		"KANDEV_HOME_DIR="+home,
		"KANDEV_INTERNAL_CONFIG_FILE="+confPath,
	)
	switch profile {
	case "e2e":
		env = append(env, "KANDEV_E2E_MOCK=true")
	case "dev":
		env = append(env, "KANDEV_DEBUG_DEV_MODE=true")
	}
	if explicit != nil {
		env = append(env, fmt.Sprintf("%s=%t", usageStartupFeatureEnv, *explicit))
	}
	return env
}

func seedUsageStartupOverride(t *testing.T, engine *usageStartupEngine, values ...*bool) {
	t.Helper()
	ctx := context.Background()
	pool, repos, closeRepos := bootUsageRepositories(t, ctx, engine.freshConfig(nil))
	_ = pool
	for _, value := range values {
		if value == nil {
			require.NoError(t, repos.RuntimeFlags.DeleteOverride(ctx, usageStartupFeatureKey))
			continue
		}
		require.NoError(t, repos.RuntimeFlags.SetOverride(ctx, usageStartupFeatureKey, *value))
	}
	closeRepos()
}

func runUsageStartupChild(t *testing.T, engine *usageStartupEngine, profile string, configured, explicit *bool, seeded bool) usageStartupObservation {
	t.Helper()
	if seeded {
		waitUsageStartupBackupBoundary()
	}
	confPath := engine.configYAML(t, configured)
	resultPath := filepath.Join(t.TempDir(), "result.json")
	cmd := exec.Command(os.Args[0], "-test.run", "^TestUsageHistoryStartupChild$", "-test.count=1")
	cmd.Env = usageStartupChildEnvironment(profile, explicit, engine.home, confPath, resultPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("startup child failed: %v\n%s", err, output)
	}
	body, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("read child result: %v\n%s", err, output)
	}
	var observation usageStartupObservation
	if err := json.Unmarshal(body, &observation); err != nil {
		t.Fatalf("decode child result: %v\n%s", err, output)
	}
	if observation.Error != "" {
		t.Fatalf("startup child reported error: %s (%s) %+v", observation.Error, observation.ErrorPhase, observation.ErrorDetail)
	}
	return observation
}

func startupBoolPtr(value bool) *bool { return &value }

func TestUsageHistoryStartupChild(t *testing.T) {
	if os.Getenv(usageStartupChildEnv) != "1" {
		return
	}
	writeResult := func(observation *usageStartupObservation) {
		encoded, err := json.Marshal(observation)
		if err != nil {
			t.Fatalf("encode startup observation: %v", err)
		}
		if err := os.WriteFile(os.Getenv(usageStartupResultEnv), encoded, 0o600); err != nil {
			t.Fatalf("write startup observation: %v", err)
		}
	}
	cfg, err := config.Load()
	if err != nil {
		writeResult(&usageStartupObservation{Error: err.Error(), ErrorPhase: "config"})
		return
	}
	if _, _, err := profiles.ApplyProfile(); err != nil {
		writeResult(&usageStartupObservation{Error: err.Error(), ErrorPhase: "profile"})
		return
	}
	defaults := runtimeflags.OptionsFromConfig(cfg).DefaultValues
	ctx := context.Background()
	pool, repos, cleanups, err := provideRepositories(ctx, cfg, nil, "usage-startup-child")
	if err != nil {
		writeResult(&usageStartupObservation{Error: err.Error(), ErrorPhase: "provideRepositories"})
		return
	}
	closeRepos := registerRepositoryCleanups(t, cleanups)
	defer func() { _ = closeRepos.close() }()

	observation := &usageStartupObservation{Worker: repos.usageHistoryControl != nil}
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	workspaceID, taskID, sessionID := "ws-"+id, "task-"+id, "session-"+id
	createToggleUsageFixture(t, ctx, repos.Task, workspaceID, taskID, sessionID, time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC))
	observation.NativeEvents = usageHistoryRowCount(t, pool, "task_usage_events", "task_id", taskID)
	observation.Bindings = usageHistoryRowCount(t, pool, "usage_collection_bindings", "task_id", taskID)
	deadline := time.Now().Add(8 * time.Second)
	for {
		observation.NativeBuckets = usageHistoryRowCount(t, pool, "session_usage_buckets", "source_record_id", taskID+"-event")
		var cursor struct {
			Complete int `db:"complete"`
		}
		cursorErr := pool.Writer().GetContext(ctx, &cursor,
			pool.Writer().Rebind(`SELECT complete FROM usage_history_migration_state WHERE source_key = 'native'`))
		observation.CursorComplete = cursorErr == nil && cursor.Complete == 1
		if cfg.Features.UsageHistory {
			if observation.NativeBuckets > 0 && observation.CursorComplete {
				break
			}
		} else if !observation.CursorComplete {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !cfg.Features.UsageHistory {
		// Off boots must not retain anything even if the worker loop was not awaited.
		time.Sleep(150 * time.Millisecond)
		observation.NativeBuckets = usageHistoryRowCount(t, pool, "session_usage_buckets", "source_record_id", taskID+"-event")
		observation.Bindings = usageHistoryRowCount(t, pool, "usage_collection_bindings", "task_id", taskID)
	}
	flags, err := runtimeflags.NewService(
		repos.RuntimeFlags,
		runtimeflags.RuntimeOptionsFromAppliedConfig(defaults, cfg),
	).ListStates(ctx)
	if err != nil {
		writeResult(&usageStartupObservation{Error: err.Error(), ErrorPhase: "runtimeflags"})
		return
	}
	for _, state := range flags {
		if state.Key != usageStartupFeatureKey {
			continue
		}
		observation.Effective = cfg.Features.UsageHistory
		observation.Source = string(state.Source)
		observation.EnvLocked = state.EnvLocked
		observation.RequiresRestart = state.RequiresRestartToApply
		observation.DefaultValue = state.DefaultValue
		observation.OverrideValue = state.OverrideValue
		break
	}
	writeResult(observation)
}

func usageHistoryRowCount(t *testing.T, pool *db.Pool, table, column, value string) int {
	t.Helper()
	return usageHistoryDBRowCount(t, pool.Writer(), table, column, value)
}

func usageHistoryDBRowCount(t *testing.T, conn *sqlx.DB, table, column, value string) int {
	t.Helper()
	var count int
	require.NoError(t, conn.GetContext(context.Background(), &count,
		conn.Rebind(fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = ?`, table, column)), value))
	return count
}

func usageStartupNativeBuckets(t *testing.T, conn *sqlx.DB, workspaceID string) int {
	t.Helper()
	var count int
	require.NoError(t, conn.GetContext(context.Background(), &count,
		conn.Rebind(`SELECT COUNT(*) FROM session_usage_buckets WHERE source = 'native' AND workspace_id = ?`), workspaceID))
	return count
}

func TestUsageHistoryStartupChoice(t *testing.T) {
	type choiceCase struct {
		name         string
		profile      string
		configured   *bool
		saved        []*bool
		explicitEnv  *bool
		want         bool
		wantSource   string
		wantOverride *bool
	}
	cases := []choiceCase{
		{name: "prod-default-on", profile: "prod", want: true, wantSource: string(runtimeflags.SourceProfile)},
		{name: "dev-default-on", profile: "dev", want: true, wantSource: string(runtimeflags.SourceProfile)},
		{name: "e2e-default-on", profile: "e2e", want: true, wantSource: string(runtimeflags.SourceProfile)},
		{name: "configured-true", profile: "prod", configured: startupBoolPtr(true), want: true, wantSource: string(runtimeflags.SourceProfile)},
		{name: "configured-false", profile: "prod", configured: startupBoolPtr(false), want: false, wantSource: string(runtimeflags.SourceDefault)},
		{name: "prod-saved-true", profile: "prod", saved: []*bool{startupBoolPtr(true)}, want: true, wantSource: string(runtimeflags.SourceOverride), wantOverride: startupBoolPtr(true)},
		{name: "prod-saved-false", profile: "prod", saved: []*bool{startupBoolPtr(false)}, want: false, wantSource: string(runtimeflags.SourceOverride), wantOverride: startupBoolPtr(false)},
		{name: "prod-env-false", profile: "prod", explicitEnv: startupBoolPtr(false), want: false, wantSource: string(runtimeflags.SourceEnv)},
		{name: "e2e-saved-false", profile: "e2e", saved: []*bool{startupBoolPtr(false)}, want: false, wantSource: string(runtimeflags.SourceOverride), wantOverride: startupBoolPtr(false)},
		{name: "configured-true-saved-false", profile: "prod", configured: startupBoolPtr(true), saved: []*bool{startupBoolPtr(false)}, want: false, wantSource: string(runtimeflags.SourceOverride), wantOverride: startupBoolPtr(false)},
		{name: "configured-false-saved-true", profile: "prod", configured: startupBoolPtr(false), saved: []*bool{startupBoolPtr(true)}, want: true, wantSource: string(runtimeflags.SourceOverride), wantOverride: startupBoolPtr(true)},
		{name: "prod-saved-true-env-false", profile: "prod", saved: []*bool{startupBoolPtr(true)}, explicitEnv: startupBoolPtr(false), want: false, wantSource: string(runtimeflags.SourceEnv), wantOverride: startupBoolPtr(true)},
		{name: "prod-saved-false-env-true", profile: "prod", saved: []*bool{startupBoolPtr(false)}, explicitEnv: startupBoolPtr(true), want: true, wantSource: string(runtimeflags.SourceEnv), wantOverride: startupBoolPtr(false)},
		{name: "e2e-saved-false-env-true", profile: "e2e", saved: []*bool{startupBoolPtr(false)}, explicitEnv: startupBoolPtr(true), want: true, wantSource: string(runtimeflags.SourceEnv), wantOverride: startupBoolPtr(false)},
		{name: "e2e-saved-true-env-false", profile: "e2e", saved: []*bool{startupBoolPtr(true)}, explicitEnv: startupBoolPtr(false), want: false, wantSource: string(runtimeflags.SourceEnv), wantOverride: startupBoolPtr(true)},
		{name: "e2e-reset-nil", profile: "e2e", saved: []*bool{startupBoolPtr(true), startupBoolPtr(false), nil}, want: true, wantSource: string(runtimeflags.SourceProfile)},
	}
	engines := []bool{false, true}
	for _, postgres := range engines {
		engineName := "sqlite"
		if postgres {
			engineName = "postgres"
		}
		t.Run(engineName, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					scrubUsageStartupEnvironment(t)
					engine := newUsageStartupEngine(t, postgres)
					if tc.saved != nil {
						seedUsageStartupOverride(t, engine, tc.saved...)
					}
					configured := "nil"
					if tc.configured != nil {
						configured = fmt.Sprintf("%t", *tc.configured)
					}
					explicit := ""
					if tc.explicitEnv != nil {
						explicit = fmt.Sprintf("%t", *tc.explicitEnv)
					}
					observation := runUsageStartupChild(t, engine, tc.profile, tc.configured, tc.explicitEnv, tc.saved != nil)
					t.Logf("choice observation engine=%s profile=%s configured=%s saved=%v env=%s -> %+v",
						engine.name, tc.profile, configured, tc.saved, explicit, observation)
					require.Equal(t, tc.want, observation.Effective)
					require.Equal(t, tc.wantSource, observation.Source)
					require.Equal(t, tc.wantSource == string(runtimeflags.SourceEnv), observation.EnvLocked)
					require.False(t, observation.RequiresRestart)
					require.Equal(t, tc.wantOverride, observation.OverrideValue)
					require.Equal(t, tc.want, observation.Worker)
					require.Positive(t, observation.NativeEvents, "native ledger recording must stay independent of retained history")
					if tc.want {
						require.Positive(t, observation.Bindings, "enabled boot must admit retained bindings")
						require.Positive(t, observation.NativeBuckets, "enabled boot must retain native events")
						require.True(t, observation.CursorComplete, "enabled worker must complete the native migration cursor")
					} else {
						require.Zero(t, observation.Bindings, "disabled boot must not admit retained bindings")
						require.Zero(t, observation.NativeBuckets, "disabled boot must not retain native events")
						require.False(t, observation.CursorComplete, "disabled boot must reopen the native migration cursor")
					}
				})
			}
		})
	}
}

func createStartupUsageSession(t *testing.T, ctx context.Context, tasks *tasksqlite.Repository, workspaceID, taskID, sessionID string, at time.Time) {
	t.Helper()
	require.NoError(t, tasks.CreateWorkspace(ctx, &taskmodels.Workspace{ID: workspaceID, Name: workspaceID}))
	require.NoError(t, tasks.CreateTask(ctx, &taskmodels.Task{ID: taskID, WorkspaceID: workspaceID, Title: taskID, CreatedAt: at, UpdatedAt: at}))
	require.NoError(t, tasks.CreateTaskSession(ctx, &taskmodels.TaskSession{
		ID: sessionID, TaskID: taskID, StartedAt: at,
		Metadata: map[string]any{"acp": map[string]any{"session_id": taskID + "-transcript"}},
	}))
}

func startupNativeEvent(taskID, sessionID, eventID string, at time.Time) *taskmodels.TaskUsageEvent {
	return &taskmodels.TaskUsageEvent{
		UsageEventID: eventID, TaskID: taskID, SessionID: sessionID,
		AgentType: "claude", Model: "model", Provider: "provider",
		TokensIn: 10, TokensTotal: 10, CostSubcents: 3,
		CostSource: "models_dev_list", ContractVersion: 1, OccurredAt: at, CreatedAt: at,
	}
}

func openUsageStartupDirectDB(t *testing.T, engine *usageStartupEngine) *sqlx.DB {
	t.Helper()
	if !engine.postgres {
		raw, err := db.OpenSQLite(filepath.Join(engine.home, "data", "kandev.db"))
		require.NoError(t, err)
		conn := sqlx.NewDb(raw, "sqlite3")
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		engine.db.Host, engine.db.Port, engine.db.User, engine.db.Password, engine.db.DBName, engine.db.SSLMode)
	conn, err := sqlx.Open("pgx", dsn)
	require.NoError(t, err)
	require.NoError(t, conn.Ping())
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

type usageStartupCursor struct {
	HighWater string `db:"high_water"`
	LastKey   string `db:"last_key"`
	Complete  int    `db:"complete"`
}

func readUsageStartupCursor(t *testing.T, conn *sqlx.DB, source string) usageStartupCursor {
	t.Helper()
	var cursor usageStartupCursor
	require.NoError(t, conn.GetContext(context.Background(), &cursor,
		conn.Rebind(`SELECT high_water, last_key, complete FROM usage_history_migration_state WHERE source_key = ?`), source))
	return cursor
}

func waitUsageStartupTotal(t *testing.T, repo *analyticssqlite.Repository, workspaceID string, tokens, cost int64) {
	t.Helper()
	require.Eventually(t, func() bool {
		ctx := usagehistory.WithWorkspaceAccess(context.Background(), []string{workspaceID})
		report, err := repo.ListSessionUsage(ctx, models.SessionUsageFilter{
			WorkspaceID: workspaceID, GroupBy: "model", IncludeUndated: true,
		})
		if err != nil || report == nil {
			return false
		}
		return report.ProjectionStatus == "ready" && !report.ProjectionPending &&
			report.Totals.TotalTokens != nil && *report.Totals.TotalTokens == tokens &&
			report.Totals.CostSubcents != nil && *report.Totals.CostSubcents == cost
	}, 25*time.Second, 100*time.Millisecond, "canonical usage did not reach tokens=%d cost=%d", tokens, cost)
}

// @covers AC-COSTS-USAGE-STARTUP-002.1 AC-COSTS-USAGE-STARTUP-001.2
