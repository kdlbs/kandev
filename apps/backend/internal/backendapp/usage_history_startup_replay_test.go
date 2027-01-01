package backendapp

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/analytics/models"
	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/common/usagehistory"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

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

// @covers AC-COSTS-USAGE-STARTUP-002.1 AC-COSTS-USAGE-STARTUP-001.2
func TestUsageHistoryStartupRestartWithoutPriming(t *testing.T) {
	ctx := context.Background()
	for _, postgres := range []bool{false, true} {
		engineName := "sqlite"
		if postgres {
			engineName = "postgres"
		}
		t.Run(engineName, func(t *testing.T) {
			scrubUsageStartupEnvironment(t)
			engine := newUsageStartupEngine(t, postgres)
			at := time.Date(2026, 1, 3, 4, 5, 0, 0, time.UTC)

			offCfg := engine.freshConfig(startupBoolPtr(false))
			offPool, offRepos, closeOff := bootUsageRepositories(t, ctx, offCfg)
			workspaceID, taskID, sessionID := "ws-restart", "task-restart", "session-restart"
			createStartupUsageSession(t, ctx, offRepos.Task, workspaceID, taskID, sessionID, at)
			const initialEvents = 411
			for i := range initialEvents {
				event := startupNativeEvent(taskID, sessionID, fmt.Sprintf("restart-event-%03d", i), at.Add(time.Duration(i)*time.Second))
				require.NoError(t, offRepos.Task.CreateTaskUsageEvent(ctx, event))
			}
			duplicate := startupNativeEvent(taskID, sessionID, "restart-event-000", at)
			require.ErrorIs(t, offRepos.Task.CreateTaskUsageEvent(ctx, duplicate), tasksqlite.ErrDuplicateUsageEvent)
			erasedWorkspace, erasedTask, erasedSession := "ws-restart-erased", "task-restart-erased", "session-restart-erased"
			createStartupUsageSession(t, ctx, offRepos.Task, erasedWorkspace, erasedTask, erasedSession, at.Add(time.Hour))
			require.NoError(t, offRepos.Task.CreateTaskUsageEvent(ctx,
				startupNativeEvent(erasedTask, erasedSession, "restart-erased-event", at.Add(time.Hour))))
			require.NoError(t, offRepos.Task.DeleteWorkspace(ctx, erasedWorkspace))

			require.Zero(t, usageHistoryRowCount(t, offPool, "usage_collection_bindings", "workspace_id", workspaceID))
			require.Zero(t, usageHistoryRowCount(t, offPool, "session_usage_buckets", "source_record_id", "restart-event-000"))
			require.Equal(t, initialEvents, usageHistoryRowCount(t, offPool, "task_usage_events", "task_id", taskID))
			require.NoError(t, offRepos.RuntimeFlags.SetOverride(ctx, usageStartupFeatureKey, true))
			closeOff()

			// Persisting the Setting while disabled must recover on the next
			// ordinary enabled boot without any manual migration or backfill call.
			onCfg := engine.freshConfig(startupBoolPtr(false))
			onPool, onRepos, closeOn := bootUsageStartupRepositories(t, ctx, onCfg)
			require.True(t, onCfg.Features.UsageHistory)
			require.NotNil(t, onRepos.usageHistoryControl, "enabled restart must start one projection worker")
			onRepo, ok := onRepos.Analytics.(*analyticssqlite.Repository)
			require.True(t, ok)
			waitUsageStartupTotal(t, onRepo, workspaceID, initialEvents*10, initialEvents*3)
			require.Equal(t, initialEvents, usageStartupNativeBuckets(t, onPool.Reader(), workspaceID),
				"plain restart must retain each eligible event exactly once")
			require.Equal(t, 1, usageHistoryRowCount(t, onPool, "session_usage_buckets", "source_record_id", "restart-event-000"))
			var erasedRetained int
			require.NoError(t, onPool.Reader().GetContext(ctx, &erasedRetained, onPool.Reader().Rebind(`
				SELECT COUNT(*) FROM session_usage_buckets WHERE source_record_id IN ('restart-erased-event', 'task-restart-erased')`)))
			require.Zero(t, erasedRetained, "erased scope must stay erased across plain restart")
			cursor := readUsageStartupCursor(t, onPool.Writer(), "native")
			require.Equal(t, 1, cursor.Complete)
			var maxEventID int64
			require.NoError(t, onPool.Reader().GetContext(ctx, &maxEventID, `SELECT COALESCE(MAX(id), 0) FROM task_usage_events`))
			require.Equal(t, fmt.Sprintf("%d", maxEventID), cursor.HighWater)
			closeOn()

			// A second ordinary restart must publish the same accepted totals once.
			againCfg := engine.freshConfig(startupBoolPtr(false))
			againPool, againRepos, closeAgain := bootUsageStartupRepositories(t, ctx, againCfg)
			require.NotNil(t, againRepos.usageHistoryControl)
			againRepo, ok := againRepos.Analytics.(*analyticssqlite.Repository)
			require.True(t, ok)
			waitUsageStartupTotal(t, againRepo, workspaceID, initialEvents*10, initialEvents*3)
			require.Equal(t, initialEvents, usageStartupNativeBuckets(t, againPool.Reader(), workspaceID))
			require.Equal(t, 1, readUsageStartupCursor(t, againPool.Writer(), "native").Complete)
			closeAgain()
		})
	}
}

// @covers AC-COSTS-USAGE-STARTUP-002.1 AC-COSTS-USAGE-CONSISTENCY-001.2
func TestUsageHistoryUpgradeDefaultOnImportsExistingUsageIdempotently(t *testing.T) {
	ctx := context.Background()
	for _, postgres := range []bool{false, true} {
		engineName := "sqlite"
		if postgres {
			engineName = "postgres"
		}
		t.Run(engineName, func(t *testing.T) {
			scrubUsageStartupEnvironment(t)
			engine := newUsageStartupEngine(t, postgres)
			at := time.Date(2026, 1, 4, 5, 6, 0, 0, time.UTC)

			// Pre-upgrade installation: the shipped profile had usage history off.
			offCfg := engine.freshConfig(startupBoolPtr(false))
			offPool, offRepos, closeOff := bootUsageRepositories(t, ctx, offCfg)
			workspaceID, taskID, sessionID := "ws-upgrade", "task-upgrade", "session-upgrade"
			createStartupUsageSession(t, ctx, offRepos.Task, workspaceID, taskID, sessionID, at)
			const existingEvents = 405
			for i := range existingEvents {
				event := startupNativeEvent(taskID, sessionID, fmt.Sprintf("upgrade-event-%03d", i), at.Add(time.Duration(i)*time.Second))
				require.NoError(t, offRepos.Task.CreateTaskUsageEvent(ctx, event))
			}
			require.Zero(t, usageHistoryRowCount(t, offPool, "usage_collection_bindings", "workspace_id", workspaceID))
			require.Zero(t, usageHistoryRowCount(t, offPool, "session_usage_buckets", "source_record_id", "upgrade-event-000"))
			closeOff()

			loadDefaultProductionConfig := func() *config.Config {
				path := engine.configYAML(t, nil)
				cfg, err := config.LoadWithPath(path)
				require.NoError(t, err)
				cfg.HomeDir = engine.home
				cfg.Database = engine.db
				require.True(t, cfg.Features.UsageHistory, "production profile must enable usage history by default")
				return cfg
			}

			// First upgraded boot imports the pre-existing ledger without a
			// toggle, data migration, or startup failure.
			firstCfg := loadDefaultProductionConfig()
			firstPool, firstRepos, closeFirst := bootUsageStartupRepositories(t, ctx, firstCfg)
			require.NotNil(t, firstRepos.usageHistoryControl, "enabled default boot must start the projection worker")
			firstRepo, ok := firstRepos.Analytics.(*analyticssqlite.Repository)
			require.True(t, ok)
			waitUsageStartupTotal(t, firstRepo, workspaceID, existingEvents*10, existingEvents*3)
			require.Equal(t, existingEvents, usageStartupNativeBuckets(t, firstPool.Reader(), workspaceID))
			require.Equal(t, 1, usageHistoryRowCount(t, firstPool, "session_usage_buckets", "source_record_id", "upgrade-event-000"))
			cursor := readUsageStartupCursor(t, firstPool.Writer(), "native")
			require.Equal(t, 1, cursor.Complete)
			var maxEventID int64
			require.NoError(t, firstPool.Reader().GetContext(ctx, &maxEventID, `SELECT COALESCE(MAX(id), 0) FROM task_usage_events`))
			require.Equal(t, fmt.Sprintf("%d", maxEventID), cursor.HighWater)
			closeFirst()

			// The next default boot publishes the same accepted rows once.
			secondCfg := loadDefaultProductionConfig()
			secondPool, secondRepos, closeSecond := bootUsageStartupRepositories(t, ctx, secondCfg)
			defer closeSecond()
			require.NotNil(t, secondRepos.usageHistoryControl)
			secondRepo, ok := secondRepos.Analytics.(*analyticssqlite.Repository)
			require.True(t, ok)
			waitUsageStartupTotal(t, secondRepo, workspaceID, existingEvents*10, existingEvents*3)
			require.Equal(t, existingEvents, usageStartupNativeBuckets(t, secondPool.Reader(), workspaceID))
			require.Equal(t, 1, usageHistoryRowCount(t, secondPool, "session_usage_buckets", "source_record_id", "upgrade-event-000"))
			require.Equal(t, cursor, readUsageStartupCursor(t, secondPool.Writer(), "native"))
			require.Equal(t, existingEvents, usageHistoryRowCount(t, secondPool, "task_usage_events", "task_id", taskID))
		})
	}
}

// @covers AC-COSTS-USAGE-STARTUP-001.1 AC-COSTS-USAGE-STARTUP-001.2
func TestUsageHistoryUpgradeExplicitFalseStaysOff(t *testing.T) {
	ctx := context.Background()
	for _, postgres := range []bool{false, true} {
		for _, mode := range []string{"saved-false", "configured-false", "env-false"} {
			engineName := "sqlite"
			if postgres {
				engineName = "postgres"
			}
			t.Run(engineName+"/"+mode, func(t *testing.T) {
				scrubUsageStartupEnvironment(t)
				engine := newUsageStartupEngine(t, postgres)
				at := time.Date(2026, 1, 5, 6, 7, 0, 0, time.UTC)

				// Pre-upgrade installation: usage history off with existing
				// native events that must survive the upgrade untouched.
				offCfg := engine.freshConfig(startupBoolPtr(false))
				offPool, offRepos, closeOff := bootUsageRepositories(t, ctx, offCfg)
				workspaceID, taskID, sessionID := "ws-explicit-off", "task-explicit-off", "session-explicit-off"
				createStartupUsageSession(t, ctx, offRepos.Task, workspaceID, taskID, sessionID, at)
				const existingEvents = 43
				for i := range existingEvents {
					event := startupNativeEvent(taskID, sessionID, fmt.Sprintf("explicit-off-event-%03d", i), at.Add(time.Duration(i)*time.Second))
					require.NoError(t, offRepos.Task.CreateTaskUsageEvent(ctx, event))
				}
				if mode == "saved-false" {
					require.NoError(t, offRepos.RuntimeFlags.SetOverride(ctx, usageStartupFeatureKey, false))
				}
				require.Zero(t, usageHistoryRowCount(t, offPool, "usage_collection_bindings", "workspace_id", workspaceID))
				closeOff()

				var path string
				switch mode {
				case "saved-false":
					path = engine.configYAML(t, nil)
				case "configured-false":
					path = engine.configYAML(t, startupBoolPtr(false))
				case "env-false":
					t.Setenv(usageStartupFeatureEnv, "false")
					path = engine.configYAML(t, nil)
				}
				upgradedCfg, err := config.LoadWithPath(path)
				require.NoError(t, err)
				upgradedCfg.HomeDir = engine.home
				upgradedCfg.Database = engine.db

				upgradedPool, upgradedRepos, closeUpgraded := bootUsageStartupRepositories(t, ctx, upgradedCfg)
				defer closeUpgraded()
				require.False(t, upgradedCfg.Features.UsageHistory, "explicit false must remain effective after upgrade")
				require.Nil(t, upgradedRepos.usageHistoryControl, "explicit false must not start the projection worker")
				require.Zero(t, usageHistoryRowCount(t, upgradedPool, "usage_collection_bindings", "workspace_id", workspaceID))
				require.Zero(t, usageHistoryRowCount(t, upgradedPool, "session_usage_buckets", "source_record_id", "explicit-off-event-000"))
				require.Equal(t, existingEvents, usageHistoryRowCount(t, upgradedPool, "task_usage_events", "task_id", taskID))
				var cursorComplete int
				err = upgradedPool.Reader().GetContext(ctx, &cursorComplete,
					upgradedPool.Reader().Rebind(`SELECT complete FROM usage_history_migration_state WHERE source_key = ?`), "native")
				if err == nil {
					require.Zero(t, cursorComplete, "explicit false must not complete native migration")
				}
			})
		}
	}
}
