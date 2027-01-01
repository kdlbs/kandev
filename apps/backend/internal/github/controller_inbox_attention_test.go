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
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

type inboxTestTasks map[string]taskmodels.PRInboxTaskState

func (tasks inboxTestTasks) LoadPRInboxTaskState(_ context.Context, ids []string) (map[string]taskmodels.PRInboxTaskState, error) {
	out := make(map[string]taskmodels.PRInboxTaskState)
	for _, id := range ids {
		if task, ok := tasks[id]; ok {
			out[id] = task
		}
	}
	return out, nil
}

func newInboxTestService(t *testing.T) (*Service, inboxTestTasks) {
	t.Helper()
	store := newTestStore(t)
	client := NewMockClient()
	_, err := store.db.Exec(`INSERT INTO workspaces (id) VALUES ('workspace')`)
	require.NoError(t, err)
	s := newWorkspaceAuthenticatedTestService(t, client, store, "workspace")
	t.Cleanup(s.Stop)
	require.NoError(t, store.UpsertWorkspaceConnection(context.Background(), &WorkspaceConnection{WorkspaceID: "workspace", GitHubHost: defaultGitHubHost, Source: ConnectionSourcePAT, Login: "test-user", Status: ConnectionStatusActive, CredentialGeneration: 1}))
	tasks := inboxTestTasks{}
	s.SetInboxTaskReader(tasks)
	return s, tasks
}

func seedInboxTestPR(t *testing.T, s *Service, tasks inboxTestTasks, task string, number int) *TaskPR {
	t.Helper()
	now := s.now()
	pr := inboxTestPR(now)
	pr.ID = ""
	pr.TaskID = task
	pr.PRNumber = number
	pr.PRURL = fmt.Sprintf("https://github.com/acme/app/pull/%d", number)
	fp, err := s.WorkspaceConnectionFingerprint(context.Background(), "workspace")
	require.NoError(t, err)
	for _, g := range []*InboxEvidenceGroup{pr.InboxEvidence.Reviews, pr.InboxEvidence.ReviewHistory, pr.InboxEvidence.ReviewPolicy, pr.InboxEvidence.Checks, pr.InboxEvidence.Threads, pr.InboxEvidence.Mergeability, pr.InboxEvidence.Queue, pr.InboxEvidence.AutoMerge, pr.InboxEvidence.Workflow} {
		g.ConnectionFingerprint = fp
	}
	_, err = s.store.db.Exec(`INSERT INTO tasks (id, workspace_id) VALUES (?, 'workspace') ON CONFLICT(id) DO NOTHING`, task)
	require.NoError(t, err)
	tasks[task] = taskmodels.PRInboxTaskState{TaskID: task, WorkspaceID: "workspace", Title: task}
	require.NoError(t, s.store.CreateTaskPR(context.Background(), pr))
	return pr
}

func TestInboxAttentionPaginationGroupsSiblingsAndExcludesRunning(t *testing.T) {
	s, tasks := newInboxTestService(t)
	seedInboxTestPR(t, s, tasks, "a", 1)
	seedInboxTestPR(t, s, tasks, "a", 2)
	seedInboxTestPR(t, s, tasks, "b", 3)
	seedInboxTestPR(t, s, tasks, "c", 4)
	v := tasks["b"]
	v.Running = true
	tasks["b"] = v
	first, err := s.ListInboxAttention(context.Background(), "workspace", 1, "")
	require.NoError(t, err)
	require.Equal(t, 1, first.Count)
	require.Len(t, first.Tasks[0].PRs, 2)
	require.True(t, first.HasMore)
	next, err := s.ListInboxAttention(context.Background(), "workspace", 1, first.NextCursor)
	require.NoError(t, err)
	require.Equal(t, "c", next.Tasks[0].TaskID)
	require.False(t, next.HasMore)
}

func TestInboxAttentionAuthorizationBeforeStoreRead(t *testing.T) {
	s := newTestService(NewMockClient())
	s.SetWorkspaceAuthorizer(func(context.Context, string) error { return repoerrors.ErrWorkspaceNotFound })
	_, err := s.ListInboxAttention(context.Background(), "private", 50, "bad")
	require.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
}

func TestInboxAttentionHTTPValidationAndSafeFailure(t *testing.T) {
	s, _ := newInboxTestService(t)
	router := gin.New()
	NewController(s, testLogger(t)).RegisterHTTPRoutes(router)
	for _, query := range []string{"", "?workspace_id=workspace&limit=0", "?workspace_id=workspace&limit=abc", "?workspace_id=workspace&cursor=bad"} {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/v1/github/inbox-attention"+query, nil))
		require.Equal(t, 400, r.Code, r.Body.String())
	}
	r := httptest.NewRecorder()
	s.SetWorkspaceAuthorizer(func(context.Context, string) error { return errors.New("credential-diagnostic-must-not-leak") })
	router.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/v1/github/inbox-attention?workspace_id=workspace", nil))
	require.NotContains(t, r.Body.String(), "credential-diagnostic")
	require.Equal(t, 500, r.Code)
}

func TestInboxAttentionProviderFailureRetainsApplicableStateAndDeadline(t *testing.T) {
	s, tasks := newInboxTestService(t)
	seedInboxTestPR(t, s, tasks, "a", 1)
	retry := s.now().Add(time.Hour)
	s.recordInboxSyncOutcome(context.Background(), "workspace", &GitHubAPIError{StatusCode: 429, Body: "secret-rate-limit-payload", RetryAt: retry})
	page, err := s.ListInboxAttention(context.Background(), "workspace", 50, "")
	require.NoError(t, err)
	require.Len(t, page.Tasks, 1)
	require.False(t, page.Complete)
	require.Equal(t, PRDiscoveryHealthRateLimited, page.Health.Category)
	got, err := s.RequestInboxAttentionRefresh(context.Background(), "workspace")
	require.NoError(t, err)
	require.Equal(t, retry, *got)
	encoded, err := json.Marshal(page)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), "secret-rate-limit-payload")
}

func TestInboxAttentionOversizedTaskContinuesWithoutLosingSiblings(t *testing.T) {
	s, tasks := newInboxTestService(t)
	for n := 1; n <= inboxAttentionMaxLimit+1; n++ {
		seedInboxTestPR(t, s, tasks, "large", n)
	}
	first, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Equal(t, 1, first.Count)
	require.Len(t, first.Tasks[0].PRs, inboxAttentionMaxLimit)
	require.True(t, first.Tasks[0].PRsIncomplete)
	require.NotEmpty(t, first.NextCursor)
	second, err := s.ListInboxAttention(t.Context(), "workspace", 50, first.NextCursor)
	require.NoError(t, err)
	require.Len(t, second.Tasks, 1)
	require.Len(t, second.Tasks[0].PRs, 1)
	require.Equal(t, inboxAttentionMaxLimit+1, second.Tasks[0].PRs[0].Number)
	require.False(t, second.HasMore)
	require.Empty(t, first.Tasks[0].Revision)
	require.Empty(t, second.Tasks[0].Revision, "a fragment must not pass for the whole task")
}

func TestInboxAttentionSplitTaskKeepsWholeTaskRevision(t *testing.T) {
	s, tasks := newInboxTestService(t)
	for n := 1; n < inboxAttentionMaxLimit; n++ {
		seedInboxTestPR(t, s, tasks, "a", n)
	}
	seedInboxTestPR(t, s, tasks, "b", inboxAttentionMaxLimit)
	seedInboxTestPR(t, s, tasks, "b", inboxAttentionMaxLimit+1)
	first, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Len(t, first.Tasks, 2)
	require.True(t, first.Tasks[1].PRsIncomplete)
	second, err := s.ListInboxAttention(t.Context(), "workspace", 50, first.NextCursor)
	require.NoError(t, err)
	require.Len(t, second.Tasks, 1)
	require.Len(t, second.Tasks[0].PRs, 1)
	whole, available, err := s.ResolveInboxAttentionItem(t.Context(), "workspace", "b")
	require.NoError(t, err)
	require.True(t, available)
	require.Equal(t, whole, first.Tasks[1].Revision)
	require.Equal(t, whole, second.Tasks[0].Revision)
}

func TestInboxAttentionDelayedHealthCannotReplaceNewerAttemptOrConnection(t *testing.T) {
	s, _ := newInboxTestService(t)
	now := time.Now().UTC()
	s.SetClock(func() time.Time { return now })
	old := s.withInboxSyncScope(t.Context(), "workspace")
	now = now.Add(time.Second)
	fresh := s.withInboxSyncScope(t.Context(), "workspace")
	s.recordInboxSyncOutcome(fresh, "workspace", nil)
	s.recordInboxSyncOutcome(old, "workspace", errors.New("delayed failure"))
	fp, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", fp).State)
	connection, err := s.store.GetWorkspaceConnection(t.Context(), "workspace")
	require.NoError(t, err)
	connection.CredentialGeneration++
	require.NoError(t, s.store.UpsertWorkspaceConnection(t.Context(), connection))
	s.recordInboxSyncOutcome(fresh, "workspace", errors.New("old credential"))
	next, err := s.WorkspaceConnectionFingerprint(t.Context(), "workspace")
	require.NoError(t, err)
	require.NotEqual(t, fp, next)
	require.Equal(t, "ready", s.inboxHealthSnapshot("workspace", next).State)
}

func TestInboxAttentionHTTPAccessLossReturnsSafeNotFound(t *testing.T) {
	s, _ := newInboxTestService(t)
	s.SetWorkspaceAuthorizer(func(context.Context, string) error { return repoerrors.ErrWorkspaceNotFound })
	router := gin.New()
	NewController(s, testLogger(t)).RegisterHTTPRoutes(router)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		path := "/api/v1/github/inbox-attention?workspace_id=private"
		if method == http.MethodPost {
			path = "/api/v1/github/inbox-attention/refresh?workspace_id=private"
		}
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(method, path, nil))
		require.Equal(t, http.StatusNotFound, r.Code)
		require.NotContains(t, r.Body.String(), "private")
	}
}

func TestInboxAttentionDistinctTaskContinuationDoesNotMarkSiblingIncomplete(t *testing.T) {
	s, tasks := newInboxTestService(t)
	for n := 1; n <= 51; n++ {
		seedInboxTestPR(t, s, tasks, fmt.Sprintf("task-%03d", n), n)
	}
	first, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Len(t, first.Tasks, 50)
	require.True(t, first.HasMore)
	require.True(t, first.Complete, "enumeration is separate from intrinsic evidence coverage")
	require.False(t, first.Tasks[49].PRsIncomplete)
	last, err := s.ListInboxAttention(t.Context(), "workspace", 50, first.NextCursor)
	require.NoError(t, err)
	require.Len(t, last.Tasks, 1)
	require.False(t, last.HasMore)
}

func TestInboxAttentionEmptyBoundedScanContinuesToEligibleTask(t *testing.T) {
	s, tasks := newInboxTestService(t)
	for n := 0; n <= inboxAttentionScanLimit; n++ {
		id := fmt.Sprintf("task-%04d", n)
		seedInboxTestPR(t, s, tasks, id, n+1)
		if n < inboxAttentionScanLimit {
			task := tasks[id]
			task.Running = true
			tasks[id] = task
		}
	}
	first, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Empty(t, first.Tasks)
	require.True(t, first.HasMore)
	require.NotEmpty(t, first.NextCursor)
	last, err := s.ListInboxAttention(t.Context(), "workspace", 50, first.NextCursor)
	require.NoError(t, err)
	require.Len(t, last.Tasks, 1)
	require.Equal(t, "task-1000", last.Tasks[0].TaskID)
	require.False(t, last.HasMore)
}

func TestInboxAttentionBootScanReportsUnfinishedEnumeration(t *testing.T) {
	s, tasks := newInboxTestService(t)
	for n := 1; n <= 201; n++ {
		id := fmt.Sprintf("task-%03d", n)
		seedInboxTestPR(t, s, tasks, id, n)
		task := tasks[id]
		task.Running = n < 201
		tasks[id] = task
	}

	boot, err := s.ListInboxAttentionForBoot(t.Context(), "workspace")
	require.NoError(t, err)
	require.Zero(t, boot.Count)
	require.True(t, boot.HasMore)

	page, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Equal(t, 1, page.Count)
	require.False(t, page.HasMore)
}

func TestInboxAttentionMissingConnectionDependsOnOpenLinkedPRs(t *testing.T) {
	s, tasks := newInboxTestService(t)
	require.NoError(t, s.store.DeleteWorkspaceConnection(t.Context(), "workspace"))

	emptyPage, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Equal(t, "not_configured", emptyPage.Health.State)
	require.True(t, emptyPage.Complete)
	require.Empty(t, emptyPage.Tasks)

	seedInboxTestPR(t, s, tasks, "linked", 1)
	warnPage, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Equal(t, "not_configured", warnPage.Health.State)
	require.False(t, warnPage.Complete)
}

func TestInboxAttentionInvalidPRURLMarksIncomplete(t *testing.T) {
	s, tasks := newInboxTestService(t)
	row := seedInboxTestPR(t, s, tasks, "bad-url", 1)
	row.PRURL = "http://github.com/acme/app/pull/1?unsafe=1"
	_, err := s.store.db.Exec(`UPDATE github_task_prs SET pr_url = ? WHERE id = ?`, row.PRURL, row.ID)
	require.NoError(t, err)

	page, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.Len(t, page.Tasks, 1)
	require.Empty(t, page.Tasks[0].PRs[0].URL)
	require.False(t, page.Complete)
}
