package cleanup

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/system/database"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.1
func TestDistinctEstimate(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	f.seedStorageFiles(t)

	// Create fragmented pages and WAL activity before the measurement pass.
	writer := f.pool.Writer()
	_, err := writer.Exec(`CREATE TABLE cleanup_frag (id INTEGER PRIMARY KEY, value BLOB)`)
	require.NoError(t, err)
	for i := 0; i < 120; i++ {
		_, err = writer.Exec(`INSERT INTO cleanup_frag(value) VALUES (?)`, make([]byte, 4096))
		require.NoError(t, err)
	}
	_, err = writer.Exec(`DELETE FROM cleanup_frag WHERE id <= 100`)
	require.NoError(t, err)

	type taskFixture struct {
		taskID, sessionID, turnID string
		ageDays                   int
		payload                   map[string]any
		expectedBytes             int64
	}
	messagePayload := shellPayload
	fixtures := []taskFixture{
		{taskID: "task-age-a10", ageDays: 10, payload: messagePayload("ten-day payload")},
		{taskID: "task-age-b30", ageDays: 30, payload: messagePayload("boundary payload")},
		{taskID: "task-age-c45", ageDays: 45, payload: messagePayload("forty-five payload")},
		{taskID: "task-age-a100", ageDays: 100, payload: messagePayload("hundred-day payload")},
	}
	messageIDs := map[string]string{
		"task-age-a10": "msg-age-10", "task-age-b30": "msg-age-30",
		"task-age-c45": "msg-age-45", "task-age-a100": "msg-age-100",
	}
	for index := range fixtures {
		task := &fixtures[index]
		task.sessionID = f.seedTask(task.taskID, "COMPLETED", false)
		task.turnID = "turn-" + task.taskID
		f.seedMessage(messageIDs[task.taskID], task.taskID, task.sessionID, task.turnID, "tool_execute", task.payload)
		at := now.AddDate(0, 0, -task.ageDays)
		f.setTaskTimes(task.taskID, task.sessionID, task.turnID, at)
		raw := f.messageMetadata(messageIDs[task.taskID])
		reduced, reduceErr := models.ReduceToolPayload("tool_execute", []byte(raw), time.Unix(0, 0).UTC(), models.ToolPayloadRuleSetV1)
		require.NoError(t, reduceErr)
		require.Empty(t, reduced.Reason)
		task.expectedBytes = reduced.RemovedBytes
	}
	// History-only task has no tool rows but still contributes historical diffs.
	f.seedHistoryCandidate("change-45", "task-age-c45", "session-task-age-c45", "turn-task-age-c45", 3000, 2048, now.AddDate(0, 0, -45))
	f.seedHistoryCandidate("change-100", "task-age-a100", "session-task-age-a100", "turn-task-age-a100", 2000, 1024, now.AddDate(0, 0, -100))
	f.seedHistoryCandidate("change-30", "task-age-b30", "session-task-age-b30", "turn-task-age-b30", 500, 0, now.AddDate(0, 0, -30))
	f.seedCleanupJob("job-45", "task-age-c45", `{"workspace_id":"ws-1","status":"done","debug":"`+strings.Repeat("j", 300)+`"}`)
	_, err = writer.Exec(writer.Rebind(`UPDATE task_resource_cleanup_jobs SET state=?, completed_at=?, created_at=?, updated_at=? WHERE id='job-45'`),
		models.TaskResourceCleanupStateSucceeded, now.AddDate(0, 0, -45), now.AddDate(0, 0, -45), now.AddDate(0, 0, -45))
	require.NoError(t, err)
	jobSnapshot := f.cleanupJobSnapshot("job-45")
	reducedJob, err := models.ReduceCleanupSnapshot(jobSnapshot, "job-45", time.Unix(0, 0).UTC())
	require.NoError(t, err)
	require.Empty(t, reducedJob.Reason)

	dbSvc := database.NewService(f.pool, f.path, database.ResetDirs{}, nil, nil)
	t.Cleanup(dbSvc.StopBackground)
	svc := New(f.pool, Options{
		Candidates: repoPreviewAdapter{repo: f.tasks}, Database: dbSvc,
		DatabasePath: f.path, HomeDir: filepath.Dir(f.path),
		Now: func() time.Time { return now }, PageRows: 1, MaxAnalysisRows: 100000,
		Log: func(_ context.Context, message string, err error) { t.Logf("%s: %v", message, err) },
	})
	svc.Start(ctx)
	t.Cleanup(svc.Stop)

	beforeMessages := dumpQuery(t, f.pool.Reader(), `SELECT id, metadata FROM task_session_messages ORDER BY id`)
	beforeHistory := dumpQuery(t, f.pool.Reader(), `SELECT * FROM turn_change_sets ORDER BY id`)
	beforeJobs := dumpQuery(t, f.pool.Reader(), `SELECT * FROM task_resource_cleanup_jobs ORDER BY id`)

	standardCategories := []CategorySelection{
		{ID: CategoryToolPayloads, Enabled: true},
		{ID: CategoryHistoricalDiffs, Enabled: true},
		{ID: CategoryCleanupJobs, Enabled: true},
	}
	estimate := func(days int) Status {
		id, analyzeErr := svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: days, Unit: AgeUnitDays},
			Categories: standardCategories,
		})
		require.NoError(t, analyzeErr)
		status := waitAnalysis(t, svc, id, 15*time.Second)
		require.Equal(t, "succeeded", status.Last.State, "days=%d coverage=%+v skipped=%+v", days, status.Last.Coverage, status.Last.Skipped)
		require.True(t, status.Last.Coverage.Complete)
		require.False(t, status.Last.Coverage.Partial)
		require.Equal(t, id, status.PreviewID)
		require.NotEmpty(t, status.ManifestDigest)
		assertManifestPersisted(t, f, id, status.ManifestDigest)
		return status
	}

	status7 := estimate(7)
	require.Equal(t, int64(4), estimateRows(status7, CategoryToolPayloads))
	require.Equal(t, int64(3), estimateRows(status7, CategoryHistoricalDiffs))
	require.Equal(t, int64(1), estimateRows(status7, CategoryCleanupJobs))
	require.Equal(t, int64(4+3+1), status7.Last.Checked)

	status30 := estimate(30)
	// Exact boundary at now-30d is activity-age excluded by strict older-than.
	require.Equal(t, int64(2), estimateRows(status30, CategoryToolPayloads))
	require.Equal(t, int64(2), estimateRows(status30, CategoryHistoricalDiffs))
	require.Equal(t, int64(1), estimateRows(status30, CategoryCleanupJobs))

	status90 := estimate(90)
	require.Equal(t, int64(1), estimateRows(status90, CategoryToolPayloads))
	require.Equal(t, int64(1), estimateRows(status90, CategoryHistoricalDiffs))
	require.Equal(t, int64(0), estimateRows(status90, CategoryCleanupJobs))

	// Only logical removal bytes of eligible categories contribute to the
	// selected estimate; external Git bytes stay separate.
	history30 := estimateFor(status30, CategoryHistoricalDiffs)
	require.Equal(t, int64(5000), history30.LogicalBytes)
	require.Equal(t, int64(3072), history30.ExternalBytes)
	tool30 := estimateFor(status30, CategoryToolPayloads)
	require.Equal(t, fixtures[2].expectedBytes+fixtures[3].expectedBytes, tool30.LogicalBytes)
	job30 := estimateFor(status30, CategoryCleanupJobs)
	require.Equal(t, reducedJob.RemovedBytes, job30.LogicalBytes)
	require.Equal(t, tool30.LogicalBytes+history30.LogicalBytes+job30.LogicalBytes, status30.Last.SelectedBytes)
	require.NotEqual(t, history30.ExternalBytes, int64(0))
	require.Less(t, tool30.LogicalBytes+history30.LogicalBytes+job30.LogicalBytes, status30.Last.SelectedBytes+history30.ExternalBytes)
	require.Less(t, estimateFor(status90, CategoryToolPayloads).LogicalBytes, tool30.LogicalBytes)

	// Custom per-category age overrides the base age for that category only.
	customToolAge := 90
	id, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{
			{ID: CategoryToolPayloads, Enabled: true, Age: &Age{Value: customToolAge, Unit: AgeUnitDays}},
			{ID: CategoryHistoricalDiffs, Enabled: true},
			{ID: CategoryCleanupJobs, Enabled: true},
		},
	})
	require.NoError(t, err)
	custom := waitAnalysis(t, svc, id, 15*time.Second)
	require.Equal(t, "succeeded", custom.Last.State)
	require.Equal(t, int64(1), estimateRows(custom, CategoryToolPayloads))
	require.Equal(t, int64(2), estimateRows(custom, CategoryHistoricalDiffs))

	// Measurements distinguish database, WAL, backups, recovery, reusable pages
	// and unavailable vs measured zero.
	require.Equal(t, beforeMessages, dumpQuery(t, f.pool.Reader(), `SELECT id, metadata FROM task_session_messages ORDER BY id`))
	require.Equal(t, beforeHistory, dumpQuery(t, f.pool.Reader(), `SELECT * FROM turn_change_sets ORDER BY id`))
	require.Equal(t, beforeJobs, dumpQuery(t, f.pool.Reader(), `SELECT * FROM task_resource_cleanup_jobs ORDER BY id`))
	sources := map[string]SourceMeasurement{}
	for _, source := range custom.Storage.Sources {
		sources[source.Key] = source
	}
	require.Equal(t, "measured", sources["database"].Status)
	require.NotNil(t, sources["database"].SizeBytes)
	require.Greater(t, *sources["database"].SizeBytes, int64(0))
	require.Equal(t, "measured", sources["wal"].Status)
	require.NotNil(t, sources["wal"].SizeBytes)
	require.Equal(t, "measured", sources["backups"].Status)
	require.Equal(t, int64(6144), *sources["backups"].SizeBytes)
	require.Equal(t, "measured", sources["recovery"].Status)
	require.Equal(t, int64(768), *sources["recovery"].SizeBytes)
	require.Greater(t, custom.Storage.PageSize, int64(0))
	require.NotNil(t, custom.Storage.ReusableBytes)
	require.Nil(t, custom.Storage.Growth, "one daily sample is not a comparable growth pair")

	// A member sees only capabilities, measurements and phase; admin handles
	// and candidate details stay private.
	memberStatus, err := svc.Get(ctx, false)
	require.NoError(t, err)
	require.Empty(t, memberStatus.PreviewID)
	require.Empty(t, memberStatus.OperationID)
	require.NotNil(t, memberStatus.Last)
	require.Empty(t, memberStatus.Last.ID)
	require.Nil(t, memberStatus.Last.Categories)
	require.Nil(t, memberStatus.Storage.Database)
	encoded, err := json.Marshal(memberStatus)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "msg-age-100")
	require.NotContains(t, string(encoded), f.path)

	// Handler authorization: members read sanitized status and are refused
	// mutation before parsing; admins can analyze.
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "member-1", Role: authn.RoleMember, OrgID: "org-1"})
		c.Next()
	})
	systemGroup := router.Group("/api/v1/system")
	adminGroup := systemGroup.Group("", authz.RequireOrgScope(authz.ScopeOrgSettingsManage))
	RegisterRoutes(systemGroup, adminGroup, svc, nil)
	memberGet := httptest.NewRecorder()
	router.ServeHTTP(memberGet, httptest.NewRequest(http.MethodGet, "/api/v1/system/database/cleanup", nil))
	require.Equal(t, http.StatusOK, memberGet.Code)
	require.NotContains(t, memberGet.Body.String(), `"preview_id"`)
	memberPost := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/system/database/cleanup/analyze", strings.NewReader(`{"invalid":`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(memberPost, request)
	require.Equal(t, http.StatusForbidden, memberPost.Code)

	adminRouter := gin.New()
	adminRouter.Use(func(c *gin.Context) {
		authn.SetOnGin(c, authn.Identity{UserID: "admin-1", Role: authn.RoleAdmin, OrgID: "org-1"})
		c.Next()
	})
	adminSystem := adminRouter.Group("/api/v1/system")
	adminGroup = adminSystem.Group("", authz.RequireOrgScope(authz.ScopeOrgSettingsManage))
	RegisterRoutes(adminSystem, adminGroup, svc, nil)
	adminGet := httptest.NewRecorder()
	adminRouter.ServeHTTP(adminGet, httptest.NewRequest(http.MethodGet, "/api/v1/system/database/cleanup", nil))
	require.Equal(t, http.StatusOK, adminGet.Code)
	require.Contains(t, adminGet.Body.String(), `"preview_id"`)
}

func waitAnalysis(t *testing.T, svc *Service, id string, timeout time.Duration) Status {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		status, err := svc.Get(context.Background(), true)
		require.NoError(t, err)
		if status.Last != nil && status.Last.ID == id && status.Last.State != "running" {
			return status
		}
		time.Sleep(5 * time.Millisecond)
	}
	if status, err := svc.Get(context.Background(), true); err == nil {
		t.Logf("timeout status active=%+v last=%+v", status.Active, status.Last)
	}
	if raw, err := svc.pool.Reader().Queryx(`SELECT value FROM settings WHERE key='database_cleanup'`); err == nil {
		defer func() { _ = raw.Close() }()
		for raw.Next() {
			var value string
			_ = raw.Scan(&value)
			if len(value) > 2000 {
				value = value[:2000]
			}
			t.Logf("raw record: %s", value)
		}
	}
	t.Fatalf("analysis %s did not finish", id)
	return Status{}
}

func estimateFor(status Status, category string) CategoryEstimate {
	for _, estimate := range status.Last.Categories {
		if estimate.ID == category {
			return estimate
		}
	}
	return CategoryEstimate{}
}

func estimateRows(status Status, category string) int64 {
	return estimateFor(status, category).Rows
}

func loadPersistedManifest(t *testing.T, f *cleanupFixture, previewID string) Manifest {
	t.Helper()
	tx, err := f.pool.Reader().BeginTxx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	manifest, err := readManifestTx(context.Background(), tx, previewID)
	require.NoError(t, err)
	return *manifest
}

func assertManifestPersisted(t *testing.T, f *cleanupFixture, previewID, digest string) {
	t.Helper()
	manifest := loadPersistedManifest(t, f, previewID)
	require.Equal(t, previewID, manifest.PreviewID)
	require.NotEmpty(t, manifest.Pages)
	require.Equal(t, manifest.PageCount, len(manifest.Pages))
	require.Equal(t, digest, manifest.Digest)
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.2
func TestIncompletePreview(t *testing.T) {
	t.Run("bounded pages continue to complete coverage", func(t *testing.T) {
		f := newCleanupFixture(t)
		ctx := context.Background()
		sessionID := f.seedTask("task-partial", "COMPLETED", false)
		f.seedMessage("partial-1", "task-partial", sessionID, "turn-task-partial", "tool_execute", shellPayload("partial one"))
		f.seedMessage("partial-2", "task-partial", sessionID, "turn-task-partial", "tool_execute", shellPayload("partial two"))
		f.setTaskTimes("task-partial", sessionID, "turn-task-partial", fixtureOldTime)
		now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
		svc := New(f.pool, Options{
			Candidates: repoPreviewAdapter{repo: f.tasks}, DatabasePath: f.path, HomeDir: filepath.Dir(f.path),
			Now: func() time.Time { return now }, MaxAnalysisRows: 1, PageRows: 1,
		})
		svc.Start(ctx)
		t.Cleanup(svc.Stop)
		id, err := svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		status := waitAnalysis(t, svc, id, 10*time.Second)
		require.Equal(t, "succeeded", status.Last.State)
		require.True(t, status.Last.Coverage.Complete)
		require.False(t, status.Last.Coverage.Partial)
		require.Equal(t, int64(2), status.Last.Checked)
		require.Equal(t, int64(2), estimateRows(status, CategoryToolPayloads))
		require.Greater(t, status.Last.SelectedBytes, int64(0))
		member, err := svc.Get(ctx, false)
		require.NoError(t, err)
		require.Empty(t, member.PreviewID)
		require.Nil(t, member.Last.Categories)
		requirePreviewCacheReleased(t, svc, id)
	})

	t.Run("unsupported engine forbids analysis", func(t *testing.T) {
		pool := nonSQLitePool(t)
		svc := New(pool, Options{Candidates: repoPreviewAdapter{}})
		_, err := svc.Analyze(context.Background(), Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 7, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.ErrorContains(t, err, "unsupported")
		status, err := svc.Get(context.Background(), true)
		require.NoError(t, err)
		require.False(t, status.Supported)
		for _, capability := range status.Capabilities {
			require.False(t, capability.Available)
			require.Equal(t, "unsupported_engine", capability.Reason)
		}
	})

	t.Run("cancel leaves cancelled partial result", func(t *testing.T) {
		f := newCleanupFixture(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
		started := make(chan struct{})
		adapter := &scriptedAdapter{preview: func(previewCtx context.Context, call int, _ NormalizedSelection, _ Cursor, _ UpperBounds, _ PageLimits) (CandidatePage, error) {
			close(started)
			<-previewCtx.Done()
			return CandidatePage{}, previewCtx.Err()
		}}
		svc := New(f.pool, Options{Candidates: adapter, Now: func() time.Time { return now }, PageRows: 1})
		svc.Start(ctx)
		t.Cleanup(svc.Stop)
		id, err := svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("analysis did not start")
		}
		cancelled, err := svc.Cancel(ctx, id)
		require.NoError(t, err)
		require.Equal(t, "cancelled", cancelled.Last.State)
		require.True(t, cancelled.Last.Coverage.Partial)
		require.False(t, cancelled.Last.Coverage.Complete)
		var count int
		require.NoError(t, f.pool.Reader().Get(&count, `SELECT COUNT(*) FROM settings WHERE key=?`, "database_cleanup_preview_"+id))
		require.Zero(t, count)
	})

	t.Run("interrupted paged scan resumes once", func(t *testing.T) {
		f := newCleanupFixture(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
		pageOne := CandidateItem{Category: CategoryToolPayloads, Key: "item-a", Owner: "messages", Version: "v1", Bytes: 100}
		pageTwo := CandidateItem{Category: CategoryToolPayloads, Key: "item-b", Owner: "messages", Version: "v2", Bytes: 200}
		var mu sync.Mutex
		secondStarted := make(chan struct{})
		blockedOnce := false
		adapter := &scriptedAdapter{preview: func(previewCtx context.Context, call int, _ NormalizedSelection, cursor Cursor, _ UpperBounds, limits PageLimits) (CandidatePage, error) {
			mu.Lock()
			blocked := !blockedOnce
			if call >= 2 && blocked {
				blockedOnce = true
			}
			mu.Unlock()
			if call == 1 {
				return CandidatePage{Items: []CandidateItem{pageOne}, Next: Cursor{Category: CategoryToolPayloads, KeyAfter: "item-a"}, Upper: UpperBounds{SchemaVersion: 1}, LimitReached: true}, nil
			}
			if blocked {
				close(secondStarted)
				<-previewCtx.Done()
				return CandidatePage{}, previewCtx.Err()
			}
			if cursor.KeyAfter == "item-a" {
				return CandidatePage{Items: []CandidateItem{pageOne, pageTwo}, Next: Cursor{Category: CategoryToolPayloads, KeyAfter: "item-b"}, Done: true}, nil
			}
			return CandidatePage{Done: true}, nil
		}}
		svc := New(f.pool, Options{Candidates: adapter, Now: func() time.Time { return now }, PageRows: 2})
		svc.Start(ctx)
		t.Cleanup(svc.Stop)
		id, err := svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		select {
		case <-secondStarted:
		case <-time.After(5 * time.Second):
			t.Fatal("second page did not start")
		}
		svc.Stop()
		restarted := New(f.pool, Options{Candidates: adapter, Now: func() time.Time { return now }, PageRows: 2})
		restarted.Start(ctx)
		t.Cleanup(restarted.Stop)
		status := waitAnalysis(t, restarted, id, 10*time.Second)
		require.Equal(t, "succeeded", status.Last.State)
		require.Equal(t, int64(2), status.Last.Checked)
		require.Equal(t, int64(300), status.Last.SelectedBytes)
		require.Equal(t, int64(2), estimateRows(status, CategoryToolPayloads))
		manifest := loadPersistedManifest(t, f, id)
		keys := map[string]int{}
		for _, page := range manifest.Pages {
			for _, item := range page.Items {
				keys[item.Key]++
			}
		}
		require.Equal(t, map[string]int{"item-a": 1, "item-b": 1}, keys)
		requirePreviewCacheReleased(t, restarted, id)
	})

	t.Run("partial adapter scan cannot look complete", func(t *testing.T) {
		f := newCleanupFixture(t)
		ctx := context.Background()
		now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
		adapter := &scriptedAdapter{preview: func(context.Context, int, NormalizedSelection, Cursor, UpperBounds, PageLimits) (CandidatePage, error) {
			return CandidatePage{
				Items: []CandidateItem{{Category: CategoryToolPayloads, Key: "item-a", Owner: "messages", Bytes: 80}},
				Next:  Cursor{}, Done: true, Partial: true, LimitReached: true,
				Skipped: map[string]int64{"statement_budget": 1},
			}, nil
		}}
		svc := New(f.pool, Options{Candidates: adapter, Now: func() time.Time { return now }})
		svc.Start(ctx)
		t.Cleanup(svc.Stop)
		id, err := svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		status := waitAnalysis(t, svc, id, 10*time.Second)
		require.Equal(t, "partial", status.Last.State)
		require.True(t, status.Last.Coverage.Partial)
		require.False(t, status.Last.Coverage.Complete)
		require.Equal(t, "scan_limit", status.Last.Coverage.Reason)
		require.Equal(t, int64(80), status.Last.SelectedBytes)
		require.Equal(t, int64(1), status.Last.Skipped["statement_budget"])
		requirePreviewCacheReleased(t, svc, id)
	})
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-002.3
func TestAnalysisSlowPage(t *testing.T) {
	t.Run("first timed out page retries with frozen bounds", func(t *testing.T) {
		assertSlowPageRecovery(t, Cursor{}, 1)
	})
	t.Run("middle timed out page retries and skip-only progress continues", func(t *testing.T) {
		assertSlowPageRecovery(t, Cursor{Category: CategoryToolPayloads, KeyAfter: "item-a"}, 2)
	})
	t.Run("persistent stall exhausts bounded retries and invalidates preview", testSlowPageExhaustion)
	t.Run("changed upper bound fails closed", testSlowPageInconsistentUpper)
	t.Run("unchanged page without deadline flags fails immediately", testSlowPageUnflaggedStall)
	t.Run("adapter error interrupts retries", testSlowPageAdapterError)
	t.Run("generation change interrupts retries", testSlowPageGenerationChange)
	t.Run("cancellation interrupts a retry", testSlowPageCancellation)
}

func requirePreviewCacheReleased(t *testing.T, svc *Service, id string) {
	t.Helper()
	require.Eventually(t, func() bool {
		svc.previewMu.Lock()
		defer svc.previewMu.Unlock()
		_, ok := svc.previewSeen[id]
		return !ok
	}, 2*time.Second, 5*time.Millisecond, "preview seen cache should be released after terminal analysis")
}

type scriptedAdapter struct {
	mu      sync.Mutex
	calls   int
	preview func(context.Context, int, NormalizedSelection, Cursor, UpperBounds, PageLimits) (CandidatePage, error)
}

func (a *scriptedAdapter) PreviewPage(
	ctx context.Context,
	selection NormalizedSelection,
	cursor Cursor,
	upper UpperBounds,
	limits PageLimits,
) (CandidatePage, error) {
	a.mu.Lock()
	a.calls++
	call := a.calls
	a.mu.Unlock()
	if a.preview == nil {
		return CandidatePage{Done: true}, nil
	}
	return a.preview(ctx, call, selection, cursor, upper, limits)
}

func (a *scriptedAdapter) ApplyPage(context.Context, *sqlx.Tx, ApprovedPage) (ApplyResult, error) {
	return ApplyResult{}, errors.New("writes_disabled")
}

type stubDriver struct{}

func (stubDriver) Open(string) (driver.Conn, error) { return nil, errors.New("offline") }

type stubConnector struct{}

func (stubConnector) Connect(context.Context) (driver.Conn, error) {
	return nil, errors.New("offline")
}
func (stubConnector) Driver() driver.Driver { return stubDriver{} }

func nonSQLitePool(t *testing.T) *db.Pool {
	t.Helper()
	sqlDB := sql.OpenDB(stubConnector{})
	x := sqlx.NewDb(sqlDB, "postgres")
	t.Cleanup(func() { _ = x.Close() })
	return db.NewPool(x, x)
}
