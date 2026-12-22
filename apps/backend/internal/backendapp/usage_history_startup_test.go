//revive:disable:file-length-limit
package backendapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/analytics/models"
	analyticsrepository "github.com/kandev/kandev/internal/analytics/repository"
	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/usagecorrection"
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
	closed := false
	closeRepos := func() {
		if closed {
			return
		}
		closed = true
		for i := len(cleanups) - 1; i >= 0; i-- {
			if cleanups[i] != nil {
				_ = cleanups[i]()
			}
		}
	}
	defer closeRepos()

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
	if err := conn.GetContext(context.Background(), &count,
		conn.Rebind(fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s = ?`, table, column)), value); err != nil {
		return 0
	}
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
		{name: "prod-default-off", profile: "prod", want: false, wantSource: string(runtimeflags.SourceDefault)},
		{name: "dev-default-off", profile: "dev", want: false, wantSource: string(runtimeflags.SourceDefault)},
		{name: "e2e-default-on", profile: "e2e", want: true, wantSource: string(runtimeflags.SourceProfile)},
		{name: "configured-true", profile: "prod", configured: startupBoolPtr(true), want: true, wantSource: string(runtimeflags.SourceProfile)},
		{name: "configured-false", profile: "prod", configured: startupBoolPtr(false), want: false, wantSource: string(runtimeflags.SourceDefault)},
		{name: "prod-saved-true", profile: "prod", saved: []*bool{startupBoolPtr(true)}, want: true, wantSource: string(runtimeflags.SourceOverride), wantOverride: startupBoolPtr(true)},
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
func TestUsageHistoryStartupReplay(t *testing.T) {
	ctx := context.Background()
	for _, postgres := range []bool{false, true} {
		engineName := "sqlite"
		if postgres {
			engineName = "postgres"
		}
		t.Run(engineName, func(t *testing.T) {
			scrubUsageStartupEnvironment(t)
			engine := newUsageStartupEngine(t, postgres)
			at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)

			offCfg := engine.freshConfig(startupBoolPtr(false))
			offPool, offRepos, closeOff := bootUsageRepositories(t, ctx, offCfg)
			workspaceID, taskID, sessionID := "ws-replay", "task-replay", "session-replay"
			createStartupUsageSession(t, ctx, offRepos.Task, workspaceID, taskID, sessionID, at)
			const initialEvents = 205
			for i := range initialEvents {
				event := startupNativeEvent(taskID, sessionID, fmt.Sprintf("replay-event-%03d", i), at.Add(time.Duration(i)*time.Second))
				require.NoError(t, offRepos.Task.CreateTaskUsageEvent(ctx, event))
			}
			duplicate := startupNativeEvent(taskID, sessionID, "replay-event-000", at)
			require.ErrorIs(t, offRepos.Task.CreateTaskUsageEvent(ctx, duplicate), tasksqlite.ErrDuplicateUsageEvent)

			erasedWorkspace, erasedTask, erasedSession := "ws-erased", "task-erased", "session-erased"
			createStartupUsageSession(t, ctx, offRepos.Task, erasedWorkspace, erasedTask, erasedSession, at.Add(time.Hour))
			require.NoError(t, offRepos.Task.CreateTaskUsageEvent(ctx,
				startupNativeEvent(erasedTask, erasedSession, "erased-event", at.Add(time.Hour))))
			require.NoError(t, offRepos.Task.DeleteWorkspace(ctx, erasedWorkspace))

			require.Zero(t, usageHistoryRowCount(t, offPool, "usage_collection_bindings", "workspace_id", workspaceID))
			require.Zero(t, usageHistoryRowCount(t, offPool, "session_usage_buckets", "source_record_id", "replay-event-000"))
			require.Equal(t, initialEvents, usageHistoryRowCount(t, offPool, "task_usage_events", "task_id", taskID))
			require.NoError(t, offRepos.RuntimeFlags.SetOverride(ctx, usageStartupFeatureKey, true))
			closeOff()

			// Exercise committed bounded pages and cancellation between pages
			// without a worker running, then resume through an enabled boot.
			direct := openUsageStartupDirectDB(t, engine)
			directRepo, err := analyticssqlite.NewWithDB(direct, direct)
			require.NoError(t, err)
			require.NoError(t, directRepo.ResumeUsageHistoryAfterDisabledPeriod(ctx))
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			_, err = directRepo.BackfillUsageHistory(canceled, 50)
			require.Error(t, err)
			cursor := readUsageStartupCursor(t, direct, "native")
			require.Empty(t, cursor.LastKey, "canceled page must not commit a cursor")
			require.Zero(t, cursor.Complete)

			require.Eventually(t, func() bool {
				_, backfillErr := directRepo.BackfillUsageHistory(ctx, 50)
				if backfillErr != nil {
					return false
				}
				cursor = readUsageStartupCursor(t, direct, "native")
				return cursor.LastKey != "" && cursor.Complete == 0
			}, 15*time.Second, 50*time.Millisecond, "bounded native pages must commit a resumable cursor")
			committedCursor := cursor
			committedBuckets := usageStartupNativeBuckets(t, direct, workspaceID)
			require.Positive(t, committedBuckets)
			require.Less(t, committedBuckets, initialEvents)
			_, err = directRepo.BackfillUsageHistory(canceled, 50)
			require.Error(t, err)
			require.Equal(t, committedCursor, readUsageStartupCursor(t, direct, "native"),
				"a canceled page must not advance committed cursor progress")
			require.Equal(t, committedBuckets, usageStartupNativeBuckets(t, direct, workspaceID))
			require.NoError(t, direct.Close())

			onCfg := engine.freshConfig(startupBoolPtr(false))
			onPool, onRepos, closeOn := bootUsageStartupRepositories(t, ctx, onCfg)
			require.True(t, onCfg.Features.UsageHistory)
			require.NotNil(t, onRepos.usageHistoryControl, "enabled boot must start one projection worker")
			onRepo, ok := onRepos.Analytics.(*analyticssqlite.Repository)
			require.True(t, ok)
			waitUsageStartupTotal(t, onRepo, workspaceID, initialEvents*10, initialEvents*3)
			require.Equal(t, initialEvents, usageStartupNativeBuckets(t, onPool.Reader(), workspaceID),
				"duplicate or erased events must not create extra retained charges")
			require.Equal(t, 1, usageHistoryRowCount(t, onPool, "session_usage_buckets", "source_record_id", "replay-event-000"))
			var erasedRetained int
			require.NoError(t, onPool.Reader().GetContext(ctx, &erasedRetained, onPool.Reader().Rebind(`
				SELECT COUNT(*) FROM session_usage_buckets WHERE source_record_id IN ('erased-event', 'task-erased')`)))
			require.Zero(t, erasedRetained, "erased scope must stay erased across replay")
			// Cross-tenant/unauthorized read must remain rejected.
			deniedCtx := usagehistory.WithWorkspaceAccess(ctx, []string{"ws-other"})
			_, err = onRepo.ListSessionUsage(deniedCtx, models.SessionUsageFilter{
				WorkspaceID: workspaceID, GroupBy: "model", IncludeUndated: true,
			})
			require.ErrorIs(t, err, analyticssqlite.ErrUsageNotVisible)
			cursor = readUsageStartupCursor(t, onPool.Writer(), "native")
			require.Equal(t, 1, cursor.Complete)
			var maxEventID int64
			require.NoError(t, onPool.Reader().GetContext(ctx, &maxEventID, `SELECT COALESCE(MAX(id), 0) FROM task_usage_events`))
			require.Equal(t, fmt.Sprintf("%d", maxEventID), cursor.HighWater)

			// A reviewed correction is accepted exactly once and included in publication.
			correction := usagecorrection.Entry{
				Kind: "add", TargetEventID: "recovered-native-1", TaskID: taskID, SessionID: sessionID,
				Provider: "provider", Model: "model", AgentType: "claude",
				UsageCompleteness: "exact", CostSource: "provider_reported",
				After:      usagecorrection.Values{TokensIn: 5, TokensTotal: 5, CostSubcents: 7},
				OccurredAt: at.Add(10 * time.Minute),
			}
			tx, err := onPool.Writer().BeginTxx(ctx, nil)
			require.NoError(t, err)
			require.NoError(t, analyticssqlite.ApplyReviewedNativeCorrectionTx(
				usagehistory.WithWorkspaceAccess(ctx, []string{workspaceID}), onPool.Writer(), tx, workspaceID, correction, false))
			require.NoError(t, tx.Commit())
			waitUsageStartupTotal(t, onRepo, workspaceID, initialEvents*10+5, initialEvents*3+7)

			// Concurrent new usage written through the enabled ledger is retained once.
			concurrent := startupNativeEvent(taskID, sessionID, "replay-event-concurrent", at.Add(30*time.Minute))
			require.NoError(t, onRepos.Task.CreateTaskUsageEvent(ctx, concurrent))
			waitUsageStartupTotal(t, onRepo, workspaceID, initialEvents*10+15, initialEvents*3+10)

			// Persist off via Settings, restart, record native-only usage, then re-enable.
			require.NoError(t, onRepos.RuntimeFlags.SetOverride(ctx, usageStartupFeatureKey, false))
			// Running retention stays on until restart.
			stillOn := startupNativeEvent(taskID, sessionID, "replay-event-before-restart", at.Add(31*time.Minute))
			require.NoError(t, onRepos.Task.CreateTaskUsageEvent(ctx, stillOn))
			waitUsageStartupTotal(t, onRepo, workspaceID, initialEvents*10+25, initialEvents*3+13)
			closeOn()

			disabledCfg := engine.freshConfig(startupBoolPtr(false))
			disabledPool, disabledRepos, closeDisabled := bootUsageStartupRepositories(t, ctx, disabledCfg)
			require.False(t, disabledCfg.Features.UsageHistory)
			require.Nil(t, disabledRepos.usageHistoryControl, "disabled restart must not start a projection worker")
			offPeriod := startupNativeEvent(taskID, sessionID, "replay-event-off-period", at.Add(40*time.Minute))
			require.NoError(t, disabledRepos.Task.CreateTaskUsageEvent(ctx, offPeriod))
			require.Equal(t, initialEvents+3, usageHistoryRowCount(t, disabledPool, "task_usage_events", "task_id", taskID))
			// Off-period admission is not retained while disabled.
			require.Zero(t, usageHistoryRowCount(t, disabledPool, "session_usage_buckets", "source_record_id", "replay-event-off-period"))
			require.NoError(t, disabledRepos.RuntimeFlags.SetOverride(ctx, usageStartupFeatureKey, true))
			closeDisabled()

			replayCfg := engine.freshConfig(startupBoolPtr(false))
			replayPool, replayRepos, closeReplay := bootUsageStartupRepositories(t, ctx, replayCfg)
			require.True(t, replayCfg.Features.UsageHistory)
			replayRepo := replayRepos.Analytics.(*analyticssqlite.Repository)
			waitUsageStartupTotal(t, replayRepo, workspaceID, initialEvents*10+35, initialEvents*3+16)
			require.Equal(t, 1, usageHistoryRowCount(t, replayPool, "session_usage_buckets", "source_record_id", "replay-event-off-period"))
			require.Equal(t, 1, usageHistoryRowCount(t, replayPool, "session_usage_buckets", "source_record_id", "recovered-native-1"))
			closeReplay()

			// Reopening twice publishes the same accepted charges exactly once.
			for reopen := range 2 {
				againCfg := engine.freshConfig(startupBoolPtr(false))
				againPool, againRepos, closeAgain := bootUsageStartupRepositories(t, ctx, againCfg)
				require.NotNil(t, againRepos.usageHistoryControl)
				againRepo := againRepos.Analytics.(*analyticssqlite.Repository)
				waitUsageStartupTotal(t, againRepo, workspaceID, initialEvents*10+35, initialEvents*3+16)
				require.Equal(t, initialEvents+3, usageHistoryRowCount(t, againPool, "task_usage_events", "task_id", taskID))
				cursor := readUsageStartupCursor(t, againPool.Writer(), "native")
				require.Equal(t, 1, cursor.Complete, "reopen %d must keep the completed high water", reopen)
				closeAgain()
			}
		})
	}
}

type startupUsageWorkerStore struct {
	started   chan struct{}
	joined    chan struct{}
	startOnce sync.Once
	joinOnce  sync.Once
	mu        sync.Mutex
	runs      int
}

func newStartupUsageWorkerStore() *startupUsageWorkerStore {
	return &startupUsageWorkerStore{started: make(chan struct{}), joined: make(chan struct{})}
}

func (s *startupUsageWorkerStore) RunUsageHistoryProjectionBatch(ctx context.Context, _ int) (bool, error) {
	s.mu.Lock()
	s.runs++
	s.mu.Unlock()
	s.startOnce.Do(func() { close(s.started) })
	defer s.joinOnce.Do(func() { close(s.joined) })
	<-ctx.Done()
	return false, ctx.Err()
}

func (s *startupUsageWorkerStore) runCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs
}

type startupUsageFakeRepo struct {
	analyticsrepository.Repository
	store           *startupUsageWorkerStore
	mu              sync.Mutex
	toggleCalls     int
	lastEnabled     *bool
	reconcileCalls  int
	resumeErr       error
	reconcileHook   func()
	supportsToggle  bool
	supportsReconc  bool
	supportsProject bool
}

func newStartupUsageFakeRepo() *startupUsageFakeRepo {
	return &startupUsageFakeRepo{
		store:           newStartupUsageWorkerStore(),
		supportsToggle:  true,
		supportsReconc:  true,
		supportsProject: true,
	}
}

func (r *startupUsageFakeRepo) AdmitBindingTx(context.Context, *sqlx.Tx, usagehistory.Binding) error {
	return nil
}
func (r *startupUsageFakeRepo) RetainNativeUsageTx(context.Context, *sqlx.Tx, usagehistory.NativeUsage) error {
	return nil
}
func (r *startupUsageFakeRepo) SetUsageHistoryEnabled(enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.toggleCalls++
	copy := enabled
	r.lastEnabled = &copy
}
func (r *startupUsageFakeRepo) ResumeUsageHistoryAfterDisabledPeriod(context.Context) error {
	r.mu.Lock()
	r.reconcileCalls++
	hook, err := r.reconcileHook, r.resumeErr
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return err
}
func (r *startupUsageFakeRepo) ReopenUsageHistoryAfterDisabledPeriod(context.Context) error {
	r.mu.Lock()
	r.reconcileCalls++
	hook, err := r.reconcileHook, r.resumeErr
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return err
}
func (r *startupUsageFakeRepo) RunUsageHistoryProjectionBatch(ctx context.Context, limit int) (bool, error) {
	return r.store.RunUsageHistoryProjectionBatch(ctx, limit)
}
func (r *startupUsageFakeRepo) counts() (toggles, reconciles int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.toggleCalls, r.reconcileCalls
}

// Capability-specific wrappers expose only selected optional interfaces.
type startupUsageBaseRepo struct {
	analyticsrepository.Repository
	store   *startupUsageWorkerStore
	mu      sync.Mutex
	toggles int
}

func (r *startupUsageBaseRepo) AdmitBindingTx(context.Context, *sqlx.Tx, usagehistory.Binding) error {
	return nil
}
func (r *startupUsageBaseRepo) RetainNativeUsageTx(context.Context, *sqlx.Tx, usagehistory.NativeUsage) error {
	return nil
}

type startupUsageNoToggleRepo struct{ *startupUsageBaseRepo }

type startupUsageNoReconcileRepo struct{ *startupUsageBaseRepo }

func (r *startupUsageNoReconcileRepo) SetUsageHistoryEnabled(bool) {
	r.mu.Lock()
	r.toggles++
	r.mu.Unlock()
}

type startupUsageNoProjectionRepo struct{ *startupUsageBaseRepo }

func (r *startupUsageNoProjectionRepo) SetUsageHistoryEnabled(bool) {
	r.mu.Lock()
	r.toggles++
	r.mu.Unlock()
}
func (r *startupUsageNoProjectionRepo) ResumeUsageHistoryAfterDisabledPeriod(context.Context) error {
	return nil
}
func (r *startupUsageNoProjectionRepo) ReopenUsageHistoryAfterDisabledPeriod(context.Context) error {
	return nil
}

type startupUsageAnalyticsSeam struct {
	repo         analyticsrepository.Repository
	cleanupCalls int
}

func injectStartupAnalytics(t *testing.T) (*startupUsageAnalyticsSeam, func()) {
	t.Helper()
	original := provideAnalyticsRepository
	seam := &startupUsageAnalyticsSeam{}
	provideAnalyticsRepository = func(_ *sqlx.DB, _ *sqlx.DB) (analyticsrepository.Repository, func() error, error) {
		return seam.repo, func() error {
			seam.cleanupCalls++
			return nil
		}, nil
	}
	restored := false
	restore := func() {
		if !restored {
			restored = true
			provideAnalyticsRepository = original
		}
	}
	t.Cleanup(restore)
	return seam, restore
}

func requireStartupClosed(t *testing.T, channel <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-channel:
	default:
		t.Fatal(message)
	}
}

func requireStartupChannelOpen(t *testing.T, channel <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-channel:
		t.Fatal(message)
	default:
	}
}

// @covers AC-COSTS-USAGE-STARTUP-001.3 AC-COSTS-USAGE-STARTUP-002.1
func TestUsageHistoryStartupShutdown(t *testing.T) {
	ctx := context.Background()
	newEngine := func(t *testing.T) *usageStartupEngine {
		t.Helper()
		scrubUsageStartupEnvironment(t)
		return newUsageStartupEngine(t, false)
	}
	reopenReal := func(t *testing.T, engine *usageStartupEngine, cfg *config.Config) {
		t.Helper()
		pool, repos, closeRepos := bootUsageStartupRepositories(t, ctx, cfg)
		require.NotNil(t, pool)
		require.NotNil(t, repos.Task)
		if cfg.Features.UsageHistory {
			require.NotNil(t, repos.usageHistoryControl)
		}
		closeRepos()
	}

	t.Run("flag_read_failure_cleans_up_and_reopens", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		originalApply := applyStartupRuntimeFlagsForStorage
		applyStartupRuntimeFlagsForStorage = func(context.Context, *config.Config, *Repositories, *logger.Logger) bool { return false }
		t.Cleanup(func() { applyStartupRuntimeFlagsForStorage = originalApply })

		cfg := engine.freshConfig(startupBoolPtr(true))
		_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.Error(t, err)
		toggles, reconciles := fake.counts()
		require.Zero(t, toggles, "unresolved flags must not activate either store")
		require.Zero(t, reconciles, "unresolved flags must not reconcile the toggle")
		require.Equal(t, 1, seam.cleanupCalls, "analytics cleanup must run on unresolved boot")
		requireStartupChannelOpen(t, fake.store.started, "no projection worker may start on unresolved boot")

		applyStartupRuntimeFlagsForStorage = originalApply
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("reconciliation_failure_prevents_worker_and_cleans_up", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		fake.resumeErr = errors.New("injected reconciliation failure")
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.ErrorContains(t, err, "injected reconciliation failure")
		toggles, reconciles := fake.counts()
		require.Equal(t, 1, toggles)
		require.Equal(t, 1, reconciles)
		require.Equal(t, 1, seam.cleanupCalls)
		requireStartupChannelOpen(t, fake.store.started, "reconciliation failure must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("later_validation_failure_happens_before_usage_activation", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		cfg.Features.MultiTenancy = true
		cfg.Features.Auth = false
		_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.ErrorContains(t, err, "validate resolved feature configuration")
		toggles, reconciles := fake.counts()
		require.Zero(t, toggles, "usage activation must run after resolved flag validation")
		require.Zero(t, reconciles)
		require.Equal(t, 1, seam.cleanupCalls)
		requireStartupChannelOpen(t, fake.store.started, "later validation failure must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("cancellation_before_worker_start_cleans_up", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		cancelCtx, cancel := context.WithCancel(ctx)
		fake.reconcileHook = cancel
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		_, _, _, err := provideRepositories(cancelCtx, cfg, nil, "startup-shutdown")
		require.Error(t, err)
		toggles, reconciles := fake.counts()
		require.Equal(t, 1, toggles)
		require.Equal(t, 1, reconciles)
		require.Equal(t, 1, seam.cleanupCalls)
		requireStartupChannelOpen(t, fake.store.started, "canceled startup must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("canceled_construction_opens_no_store", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cancelCtx, cancel := context.WithCancel(ctx)
		cancel()
		_, _, _, err := provideRepositories(cancelCtx, engine.freshConfig(startupBoolPtr(true)), nil, "startup-shutdown")
		require.ErrorIs(t, err, context.Canceled)
		require.Zero(t, seam.cleanupCalls, "nothing was constructed for a canceled startup")
		toggles, reconciles := fake.counts()
		require.Zero(t, toggles)
		require.Zero(t, reconciles)
		requireStartupChannelOpen(t, fake.store.started, "canceled construction must not start a worker")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	for _, missing := range []struct {
		name   string
		repo   func(*startupUsageFakeRepo) analyticsrepository.Repository
		errMsg string
	}{
		{name: "analytics_toggle_support_required", repo: func(f *startupUsageFakeRepo) analyticsrepository.Repository {
			return &startupUsageNoToggleRepo{&startupUsageBaseRepo{store: f.store}}
		}, errMsg: "does not support usage history toggle"},
		{name: "analytics_reconciliation_support_required", repo: func(f *startupUsageFakeRepo) analyticsrepository.Repository {
			return &startupUsageNoReconcileRepo{&startupUsageBaseRepo{store: f.store}}
		}, errMsg: "does not support usage history resume"},
		{name: "analytics_projection_support_required", repo: func(f *startupUsageFakeRepo) analyticsrepository.Repository {
			return &startupUsageNoProjectionRepo{&startupUsageBaseRepo{store: f.store}}
		}, errMsg: "does not support usage history projection"},
	} {
		t.Run(missing.name, func(t *testing.T) {
			engine := newEngine(t)
			fake := newStartupUsageFakeRepo()
			seam, restoreAnalytics := injectStartupAnalytics(t)
			seam.repo = missing.repo(fake)
			cfg := engine.freshConfig(startupBoolPtr(true))
			_, _, _, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
			require.ErrorContains(t, err, missing.errMsg)
			require.Equal(t, 1, seam.cleanupCalls)
			requireStartupChannelOpen(t, fake.store.started, "missing capability must not start a worker")
			restoreAnalytics()
			reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
		})
	}

	t.Run("restore_joins_worker_before_pool_close", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		pool, repos, cleanups, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.NoError(t, err)
		require.NotNil(t, repos.usageHistoryControl)
		<-fake.store.started
		require.Greater(t, len(cleanups), 1)
		// The worker stop is appended last so the reverse cleanup order joins it first.
		require.NoError(t, cleanups[len(cleanups)-1]())
		requireStartupClosed(t, fake.store.joined, "restore must join the active projection worker")
		var one int
		require.NoError(t, pool.Writer().GetContext(ctx, &one, `SELECT 1`), "pool must remain open until after the worker joins")
		for i := len(cleanups) - 2; i >= 0; i-- {
			if cleanups[i] != nil {
				require.NoError(t, cleanups[i]())
			}
		}
		require.Equal(t, 1, seam.cleanupCalls)
		require.Error(t, pool.Writer().GetContext(ctx, &one, `SELECT 1`), "pool must close after cleanup")
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})

	t.Run("restore_permanently_closes_while_paused", func(t *testing.T) {
		engine := newEngine(t)
		fake := newStartupUsageFakeRepo()
		seam, restoreAnalytics := injectStartupAnalytics(t)
		seam.repo = fake
		cfg := engine.freshConfig(startupBoolPtr(true))
		_, repos, cleanups, err := provideRepositories(ctx, cfg, nil, "startup-shutdown")
		require.NoError(t, err)
		control := repos.usageHistoryControl
		require.NotNil(t, control)
		<-fake.store.started
		require.NoError(t, control.pause())
		requireStartupClosed(t, fake.store.joined, "pause must join the active worker")
		holdClosed := false
		control.mu.Lock()
		control.beforeStop = func() error { holdClosed = true; return nil }
		control.mu.Unlock()
		require.NoError(t, repos.UsageHistoryStop())
		require.True(t, holdClosed, "restore must release the held reader before closing")
		require.ErrorIs(t, control.resume(), context.Canceled)
		require.Equal(t, 1, fake.store.runCount(), "a late E2E resume cannot resurrect a closed projection")
		for i := len(cleanups) - 1; i >= 0; i-- {
			if cleanups[i] != nil {
				require.NoError(t, cleanups[i]())
			}
		}
		require.Equal(t, 1, seam.cleanupCalls)
		restoreAnalytics()
		reopenReal(t, engine, engine.freshConfig(startupBoolPtr(true)))
	})
}
