package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func inboxHealthAttempt(s *Service, rows ...*TaskPR) context.Context {
	return withInboxSyncTargets(s.withInboxSyncScope(context.Background(), "workspace"), inboxRowHealthTargets(rows))
}

func inboxAttentionTestHandler(t *testing.T, s *Service) http.Handler {
	t.Helper()
	router := gin.New()
	NewController(s, testLogger(t)).RegisterHTTPRoutes(router)
	return router
}

func readInboxAttentionTestPage(t *testing.T, handler http.Handler) InboxAttentionPage {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/github/inbox-attention?workspace_id=workspace", nil)
	handler.ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	var page InboxAttentionPage
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &page))
	return page
}

// @covers AC-INTEGRATIONS-INBOX-PR-ATTENTION-001.12
func TestInboxAttentionHealthLocalAdmission(t *testing.T) {
	t.Run("local admission leaves ready health unchanged", testInboxLocalAdmissionLeavesHealthUnchanged)
	t.Run("provider limits survive local waits until same-target recovery", testInboxProviderLimitsSurviveLocalWaits)
}

func testInboxLocalAdmissionLeavesHealthUnchanged(t *testing.T) {
	s, tasks := newInboxTestService(t)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return now })
	a := seedInboxRefreshPR(t, s, tasks, "running-a", 1)
	seedInboxRefreshPR(t, s, tasks, "running-b", 2)
	tasks[a.TaskID] = runningInboxTask(tasks[a.TaskID])
	tasks["running-b"] = runningInboxTask(tasks["running-b"])
	handler := inboxAttentionTestHandler(t, s)

	baseline := readInboxAttentionTestPage(t, handler)
	require.Equal(t, inboxHealthReady, baseline.Health.State)
	require.Nil(t, baseline.Health.ObservedAt)
	require.Nil(t, baseline.Health.RetryAt)
	require.True(t, baseline.Complete)
	require.Empty(t, baseline.Tasks, "running task rows are excluded")

	for _, reason := range []string{rateLimitBlockBackgroundPacing, rateLimitBlockBackgroundBusy, rateLimitBlockInteractiveWaiting} {
		t.Run(reason, func(t *testing.T) {
			retryAt := now.Add(2 * time.Second)
			local := func() error {
				return fmt.Errorf("background refresh admission: %w", &AdmissionDeferredError{
					Delay: time.Second, RetryAt: retryAt, RetrySource: RetrySourceConservativeFallback, Reason: reason,
				})
			}
			joined := errors.Join(local(), fmt.Errorf("sibling association admission: %w", &AdmissionDeferredError{
				Delay: time.Second, RetryAt: retryAt, RetrySource: RetrySourceConservativeFallback, Reason: reason,
			}))
			s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", joined)

			page := readInboxAttentionTestPage(t, handler)
			require.Equal(t, inboxHealthReady, page.Health.State)
			require.Empty(t, page.Health.Category)
			require.Nil(t, page.Health.ObservedAt, "local admission is not a health observation")
			require.Nil(t, page.Health.RetryAt)
			require.True(t, page.Complete)
			require.Empty(t, page.Tasks, "running task rows remain excluded")
		})
	}
}

func runningInboxTask(task taskmodels.PRInboxTaskState) taskmodels.PRInboxTaskState {
	task.Running = true
	return task
}

func testInboxProviderLimitsSurviveLocalWaits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit func(time.Time) error
	}{
		{
			name: "primary reset",
			limit: func(deadline time.Time) error {
				return &GitHubAPIError{StatusCode: http.StatusTooManyRequests, RetryAt: deadline, RetrySource: RetrySourcePrimaryReset}
			},
		},
		{
			name: "secondary fallback",
			limit: func(deadline time.Time) error {
				return &AdmissionDeferredError{Reason: rateLimitBlockSecondary, RetryAt: deadline, RetrySource: RetrySourceConservativeFallback}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) { testInboxProviderLimitSurvivesLocalWait(t, tc.limit) })
	}
}

func testInboxProviderLimitSurvivesLocalWait(t *testing.T, limit func(time.Time) error) {
	s, tasks := newInboxTestService(t)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return now })
	a := seedInboxRefreshPR(t, s, tasks, "running-a", 1)
	b := seedInboxRefreshPR(t, s, tasks, "running-b", 2)
	tasks[a.TaskID] = runningInboxTask(tasks[a.TaskID])
	tasks[b.TaskID] = runningInboxTask(tasks[b.TaskID])
	handler := inboxAttentionTestHandler(t, s)
	deadline := now.Add(time.Hour)
	localRetryAt := now.Add(2 * time.Second)
	localAdmission := fmt.Errorf("background refresh admission: %w", &AdmissionDeferredError{
		Delay: time.Second, RetryAt: localRetryAt, RetrySource: RetrySourceConservativeFallback,
		Reason: rateLimitBlockBackgroundPacing,
	})
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", errors.Join(localAdmission, limit(deadline)))

	failed := readInboxAttentionTestPage(t, handler)
	require.Equal(t, "degraded", failed.Health.State)
	require.Equal(t, PRDiscoveryHealthRateLimited, failed.Health.Category)
	require.Equal(t, now, *failed.Health.ObservedAt)
	require.Equal(t, deadline, *failed.Health.RetryAt)
	require.False(t, failed.Complete)
	require.Empty(t, failed.Tasks)

	now = now.Add(30 * time.Second)
	localRetryAt = now.Add(2 * time.Second)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", fmt.Errorf("refresh deferred: %w", &AdmissionDeferredError{
		Delay: 2 * time.Second, RetryAt: localRetryAt,
		RetrySource: RetrySourceConservativeFallback, Reason: rateLimitBlockBackgroundPacing,
	}))
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, b), "workspace", nil)

	retained := readInboxAttentionTestPage(t, handler)
	require.Equal(t, "degraded", retained.Health.State)
	require.Equal(t, PRDiscoveryHealthRateLimited, retained.Health.Category)
	require.Equal(t, time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC), *retained.Health.ObservedAt)
	require.Equal(t, deadline, *retained.Health.RetryAt)
	require.True(t, localRetryAt.Before(*retained.Health.RetryAt))

	now = deadline.Add(time.Minute)
	expired := readInboxAttentionTestPage(t, handler)
	require.Equal(t, "degraded", expired.Health.State, "deadline expiry does not observe recovery")
	require.Equal(t, deadline, *expired.Health.RetryAt)

	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", nil)
	recovered := readInboxAttentionTestPage(t, handler)
	require.Equal(t, inboxHealthReady, recovered.Health.State)
	require.Empty(t, recovered.Health.Category)
	require.Nil(t, recovered.Health.RetryAt)
	require.True(t, recovered.Complete)
}

func TestInboxAttentionHealthReportsOnlyOverdueOrActionableFailures(t *testing.T) {
	s, tasks := newInboxTestService(t)
	observed := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	now := observed
	s.SetClock(func() time.Time { return now })
	s.startedAt = observed
	pr := seedInboxRefreshPR(t, s, tasks, "a", 1)
	handler := inboxAttentionTestHandler(t, s)

	now = observed.Add(2 * time.Minute)
	current := readInboxAttentionTestPage(t, handler)
	require.True(t, current.Complete, "a healthy poll interval is not out of date")
	require.Equal(t, inboxHealthReady, current.Health.State)

	s.recordInboxSyncOutcome(inboxHealthAttempt(s, pr), "workspace", errors.New("one failed poll"))
	transient := readInboxAttentionTestPage(t, handler)
	require.False(t, transient.Complete)
	require.Equal(t, "unknown", transient.Health.State)
	require.Empty(t, transient.Health.Category)

	now = observed.Add(inboxEvidenceFreshnessWindow + time.Second)
	failing := readInboxAttentionTestPage(t, handler)
	require.Equal(t, inboxHealthDegraded, failing.Health.State)
	require.Equal(t, PRDiscoveryHealthUnavailable, failing.Health.Category)

	s.recordInboxSyncOutcome(inboxHealthAttempt(s, pr), "workspace", nil)
	overdue := readInboxAttentionTestPage(t, handler)
	require.Equal(t, inboxHealthDegraded, overdue.Health.State, "missed refreshes need no recorded failure")
	require.Equal(t, PRDiscoveryHealthUnavailable, overdue.Health.Category)

	now = observed.Add(inboxEvidenceFreshnessWindow + 2*time.Second)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, pr), "workspace", ErrGitHubConnectionInvalid)
	require.Equal(t, inboxHealthAuthRequired, readInboxAttentionTestPage(t, handler).Health.State)

	s.recordInboxSyncOutcome(inboxHealthAttempt(s, pr), "workspace", nil)
	s.startedAt = now
	restarted := readInboxAttentionTestPage(t, handler)
	require.False(t, restarted.Complete)
	require.Equal(t, "unknown", restarted.Health.State, "time without a running backend is not a failure")
}

func TestInboxAttentionHealthRetainsOtherFailedTargetAndDeadline(t *testing.T) {
	s, tasks := newInboxTestService(t)
	a := seedInboxRefreshPR(t, s, tasks, "a", 1)
	b := seedInboxRefreshPR(t, s, tasks, "b", 2)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return now })
	deadline := now.Add(time.Hour)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", &GitHubAPIError{StatusCode: 429, RetryAt: deadline})
	now = now.Add(time.Minute)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, b), "workspace", nil)
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	health := s.inboxHealthSnapshot("workspace", fp)
	require.Equal(t, "degraded", health.State)
	require.Equal(t, deadline, *health.RetryAt)
	retry, err := s.InboxAttentionRetryAt(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, deadline, *retry)
	now = deadline.Add(time.Minute)
	require.Equal(t, "degraded", s.inboxHealthSnapshot("workspace", fp).State, "deadline expiry does not observe recovery")
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", nil)
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", fp).State)
}

func TestInboxAttentionHealthIgnoresFailedTargetsAfterIrrelevance(t *testing.T) {
	for _, change := range []string{"unlink", "terminal", "retirement", "archive"} {
		t.Run(change, func(t *testing.T) {
			s, tasks := newInboxTestService(t)
			row := seedInboxRefreshPR(t, s, tasks, "a", 1)
			s.recordInboxSyncOutcome(inboxHealthAttempt(s, row), "workspace", errors.New("unavailable"))
			fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
			require.NoError(t, err)
			require.Equal(t, "degraded", s.inboxHealthSnapshot("workspace", fp).State)
			switch change {
			case "unlink":
				_, err = s.store.db.Exec(`UPDATE github_task_prs SET detached_at = ? WHERE id = ?`, s.now(), row.ID)
				require.NoError(t, err)
			case "terminal":
				row.State = prStateClosed
				require.NoError(t, s.store.UpdateTaskPR(t.Context(), row))
			case "retirement":
				watch := &PRWatch{WorkspaceID: row.WorkspaceID, SessionID: "session", TaskID: row.TaskID, RepositoryID: row.RepositoryID, Owner: row.Owner, Repo: row.Repo, PRNumber: row.PRNumber, Branch: row.HeadBranch}
				require.NoError(t, s.store.CreatePRWatch(t.Context(), watch))
				_, err = s.store.RetirePRWatch(t.Context(), watch.ID, s.now())
				require.NoError(t, err)
			case "running", "archive":
				task := tasks[row.TaskID]
				task.Running, task.Archived = change == "running", change == "archive"
				tasks[row.TaskID] = task
			}
			require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", fp).State)
		})
	}
}

func TestInboxAttentionHealthConnectionSwitchAndSameTargetOrdering(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "a", 1)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return now })
	old := inboxHealthAttempt(s, row)
	now = now.Add(time.Minute)
	fresh := inboxHealthAttempt(s, row)
	s.recordInboxSyncOutcome(fresh, "workspace", nil)
	s.recordInboxSyncOutcome(old, "workspace", errors.New("late failure"))
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", fp).State)
	now = now.Add(time.Minute)
	failure := inboxHealthAttempt(s, row)
	s.recordInboxSyncOutcome(failure, "workspace", errors.New("current failure"))
	require.Equal(t, "degraded", s.inboxHealthSnapshot("workspace", fp).State)
	connection, err := s.store.GetWorkspaceConnection(t.Context(), "workspace")
	require.NoError(t, err)
	connection.CredentialGeneration++
	require.NoError(t, s.store.UpsertWorkspaceConnection(t.Context(), connection))
	next, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.NotEqual(t, fp, next)
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", next).State)
	s.recordInboxSyncOutcome(failure, "workspace", errors.New("obsolete credential"))
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", next).State)
}

func TestInboxAttentionHealthRelevancePassPrunesReadyTombstones(t *testing.T) {
	s, tasks := newInboxTestService(t)
	a := seedInboxRefreshPR(t, s, tasks, "a", 1)
	b := seedInboxRefreshPR(t, s, tasks, "b", 2)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", errors.New("failed live target"))
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, b), "workspace", nil)
	b.State = prStateClosed
	require.NoError(t, s.store.UpdateTaskPR(t.Context(), b))
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, "degraded", s.inboxHealthSnapshot("workspace", fp).State)
	key := "workspace\x00" + fp + "\x00" + inboxMonitorTarget(b.WorkspaceID, b.GitHubHost, b.Owner, b.Repo, b.PRNumber)
	s.inboxHealthMu.Lock()
	_, retained := s.inboxHealth[key]
	s.inboxHealthMu.Unlock()
	require.False(t, retained, "irrelevant ready entries leave the ledger during its bounded relevance pass")
}

func TestInboxAttentionHealthLiveSiblingKeepsRetiredTargetFailureRelevant(t *testing.T) {
	s, tasks := newInboxTestService(t)
	a := seedInboxRefreshPR(t, s, tasks, "a", 1)
	seedInboxRefreshPR(t, s, tasks, "b", 1)
	watch := &PRWatch{WorkspaceID: a.WorkspaceID, SessionID: "session", TaskID: a.TaskID, RepositoryID: a.RepositoryID, Owner: a.Owner, Repo: a.Repo, PRNumber: a.PRNumber, Branch: a.HeadBranch}
	require.NoError(t, s.store.CreatePRWatch(t.Context(), watch))
	_, err := s.store.RetirePRWatch(t.Context(), watch.ID, s.now())
	require.NoError(t, err)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", errors.New("target unavailable"))
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, "degraded", s.inboxHealthSnapshot("workspace", fp).State, "a live sibling still depends on this provider target")
}

func TestInboxAttentionHealthPrefetchedCandidatesBoundAndAbsence(t *testing.T) {
	s, tasks := newInboxTestService(t)
	a := seedInboxRefreshPR(t, s, tasks, "a", 1)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, a), "workspace", errors.New("failed target"))
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	partial := withInboxHealthCandidates(t.Context(), nil, false)
	require.Equal(t, "degraded", s.inboxHealthSnapshotContext(partial, "workspace", fp).State, "a continuation cannot prove absence")
	a.State = prStateClosed
	require.NoError(t, s.store.UpdateTaskPR(t.Context(), a))
	require.Equal(t, "ready", s.inboxHealthSnapshotContext(partial, "workspace", fp).State, "exact target lookup removes a terminal failure beyond the bounded scan")
	complete := withInboxHealthCandidates(t.Context(), nil, true)
	require.Equal(t, "ready", s.inboxHealthSnapshotContext(complete, "workspace", fp).State, "complete prefetched absence proves irrelevance")
	rows := make([]*TaskPR, inboxAttentionScanLimit+1)
	for i := range rows {
		rows[i] = a
	}
	bounded := withInboxHealthCandidates(t.Context(), rows, true)
	got, full, err := s.loadInboxHealthCandidates(bounded, "workspace")
	require.NoError(t, err)
	require.Len(t, got, inboxAttentionScanLimit)
	require.False(t, full, "sentinel proves enumeration is incomplete")
}

func TestInboxAttentionHealthPrunesReadyWithoutOtherFailures(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "done", 1)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, row), "workspace", nil)
	require.Len(t, s.inboxHealth, 1)
	row.State = prStateClosed
	require.NoError(t, s.store.UpdateTaskPR(t.Context(), row))
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", fp).State)
	require.Empty(t, s.inboxHealth)
}

func TestInboxAttentionHealthRunningRetainsDeadline(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "active", 1)
	deadline := s.now().Add(time.Hour)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, row), "workspace", &GitHubAPIError{StatusCode: 429, RetryAt: deadline})
	task := tasks[row.TaskID]
	task.Running = true
	tasks[row.TaskID] = task
	retry, err := s.InboxAttentionRetryAt(t.Context(), "workspace")
	require.NoError(t, err)
	require.NotNil(t, retry)
	require.Equal(t, deadline, *retry)
	task.Running = false
	tasks[row.TaskID] = task
	retry, err = s.InboxAttentionRetryAt(t.Context(), "workspace")
	require.NoError(t, err)
	require.NotNil(t, retry)
	require.Equal(t, deadline, *retry)
}

func TestInboxAttentionHealthPRNumberWatchRetirementPrunesFailure(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxRefreshPR(t, s, tasks, "pr-retired", 7)
	s.recordInboxSyncOutcome(inboxHealthAttempt(s, row), "workspace", errors.New("unavailable"))
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, "degraded", s.inboxHealthSnapshot("workspace", fp).State)

	watch := &PRWatch{
		WorkspaceID: row.WorkspaceID, SessionID: "session", TaskID: row.TaskID,
		RepositoryID: row.RepositoryID, Owner: row.Owner, Repo: row.Repo,
		PRNumber: row.PRNumber, Branch: "renamed-branch",
	}
	require.NoError(t, s.store.CreatePRWatch(t.Context(), watch))
	_, err = s.store.RetirePRWatch(t.Context(), watch.ID, s.now())
	require.NoError(t, err)
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", fp).State)
}

func TestInboxAttentionRefreshTargetsFilterTasksAndNormalizeHost(t *testing.T) {
	s, tasks := newInboxTestService(t)
	archived := seedInboxRefreshPR(t, s, tasks, "archived", 1)
	ephemeral := seedInboxRefreshPR(t, s, tasks, "ephemeral", 2)
	running := seedInboxRefreshPR(t, s, tasks, "running", 3)
	archivedState := tasks[archived.TaskID]
	archivedState.Archived = true
	tasks[archived.TaskID] = archivedState
	ephemeralState := tasks[ephemeral.TaskID]
	ephemeralState.Ephemeral = true
	tasks[ephemeral.TaskID] = ephemeralState
	runningState := tasks[running.TaskID]
	runningState.Running = true
	tasks[running.TaskID] = runningState
	running.GitHubHost = "https://github.com"

	resolved := &resolvedServiceClient{credential: &ResolvedCredential{GitHubHost: defaultGitHubHost}}
	eligible, refs, err := s.inboxRefreshTargets(t.Context(), "workspace", []*TaskPR{archived, ephemeral, running}, resolved, &WorkspaceSettings{RepoScopeMode: RepoScopeModeAll})
	require.NoError(t, err)
	require.Len(t, eligible, 1)
	require.Equal(t, running.TaskID, eligible[0].TaskID)
	require.Len(t, refs, 1)
	require.Equal(t, 3, refs[0].Number)
}
