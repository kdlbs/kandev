package github

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func inboxHealthAttempt(s *Service, rows ...*TaskPR) context.Context {
	return withInboxSyncTargets(s.withInboxSyncScope(context.Background(), "workspace"), inboxRowHealthTargets(rows))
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
