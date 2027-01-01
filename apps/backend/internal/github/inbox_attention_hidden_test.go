package github

import (
	"context"
	"fmt"
	"testing"
	"time"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type inboxAttentionSidecarRows []taskmodels.InboxItemSidecar

func (rows inboxAttentionSidecarRows) ListInboxItemSidecars(
	_ context.Context,
	userID, workspaceID string,
	now time.Time,
) ([]taskmodels.InboxItemSidecar, error) {
	var result []taskmodels.InboxItemSidecar
	for _, row := range rows {
		if row.UserID != userID || row.WorkspaceID != workspaceID {
			continue
		}
		if row.State == taskmodels.InboxItemSidecarSnoozed && (row.SnoozeUntil == nil || !row.SnoozeUntil.After(now)) {
			continue
		}
		result = append(result, row)
	}
	return result, nil
}

func updateInboxAttentionPRHead(t *testing.T, s *Service, id, head string) {
	t.Helper()
	pr, err := s.store.GetTaskPRByID(t.Context(), id)
	require.NoError(t, err)
	pr.HeadSHA = head
	for _, group := range []*InboxEvidenceGroup{
		pr.InboxEvidence.Reviews, pr.InboxEvidence.ReviewHistory, pr.InboxEvidence.ReviewPolicy,
		pr.InboxEvidence.Checks, pr.InboxEvidence.Threads, pr.InboxEvidence.Mergeability,
		pr.InboxEvidence.Queue, pr.InboxEvidence.AutoMerge, pr.InboxEvidence.Workflow,
	} {
		group.HeadSHA = head
	}
	pr.WorkflowAttention.HeadSHA = head
	require.NoError(t, s.store.UpdateTaskPR(t.Context(), pr))
}

func TestInboxAttentionHiddenFiltersBeforePagingAndBoot(t *testing.T) {
	s, tasks := newInboxTestService(t)
	prA := seedInboxTestPR(t, s, tasks, "a", 1)
	seedInboxTestPR(t, s, tasks, "b", 2)
	seedInboxTestPR(t, s, tasks, "c", 3)
	initial, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "needs-you", 10, "")
	require.NoError(t, err)
	require.Len(t, initial.Tasks, 3)
	require.NotEmpty(t, initial.Tasks[0].Revision)
	repeated, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "needs-you", 10, "")
	require.NoError(t, err)
	require.Equal(t, initial.Tasks[0].Revision, repeated.Tasks[0].Revision, "unchanged polling must preserve the revision")

	wake := s.now().Add(time.Hour)
	s.inboxItemSidecarReader = inboxAttentionSidecarRows{{
		UserID: "user-a", WorkspaceID: "workspace", Kind: taskmodels.InboxItemKindPullRequest,
		Key: "a", Revision: initial.Tasks[0].Revision, State: taskmodels.InboxItemSidecarSnoozed, SnoozeUntil: &wake,
	}}
	visible, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "needs-you", 1, "")
	require.NoError(t, err)
	require.Len(t, visible.Tasks, 1)
	require.Equal(t, "b", visible.Tasks[0].TaskID, "hidden task must be filtered before limit")
	require.Equal(t, 1, visible.HiddenTotal)
	require.Equal(t, wake, *visible.NextWakeAt)
	repeated, err = s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "needs-you", 1, "")
	require.NoError(t, err)
	require.Len(t, repeated.Tasks, 1)
	require.Equal(t, "b", repeated.Tasks[0].TaskID, "unchanged polling must keep the snoozed task hidden")
	require.Equal(t, 1, repeated.HiddenTotal)

	hidden, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "hidden", 1, "")
	require.NoError(t, err)
	require.Len(t, hidden.Tasks, 1)
	require.Equal(t, "a", hidden.Tasks[0].TaskID)
	require.Equal(t, 1, hidden.HiddenTotal)
	require.NotNil(t, hidden.Tasks[0].Hidden)

	boot, err := s.ListInboxAttentionForBootUser(t.Context(), "workspace", "user-a")
	require.NoError(t, err)
	require.Equal(t, 2, boot.Count, "boot count must omit hidden PR items")
	otherUser, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-b", "needs-you", 10, "")
	require.NoError(t, err)
	require.Len(t, otherUser.Tasks, 3, "hidden state is scoped to the current user")

	updateInboxAttentionPRHead(t, s, prA.ID, "new-head")
	returned, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "needs-you", 10, "")
	require.NoError(t, err)
	require.Len(t, returned.Tasks, 3, "changed pull request revision should wake the snoozed task")
	returnedRevision := ""
	for _, task := range returned.Tasks {
		if task.TaskID == "a" {
			returnedRevision = task.Revision
		}
	}
	require.NotEmpty(t, returnedRevision)
	hiddenAfterChange, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "hidden", 50, "")
	require.NoError(t, err)
	require.Empty(t, hiddenAfterChange.Tasks, "a stale revision must not remain in Snoozed")
	require.Zero(t, hiddenAfterChange.HiddenTotal)

	polled, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "needs-you", 10, "")
	require.NoError(t, err)
	require.Len(t, polled.Tasks, 3)
	for _, task := range polled.Tasks {
		if task.TaskID == "a" {
			require.Equal(t, returnedRevision, task.Revision, "same pull request state must keep a stable revision")
		}
	}
}

func TestInboxAttentionHiddenListsSixtyAndLeavesNoNeedsYouRows(t *testing.T) {
	s, tasks := newInboxTestService(t)
	for i := 1; i <= 60; i++ {
		seedInboxTestPR(t, s, tasks, fmt.Sprintf("task-%02d", i), i)
	}
	initial, err := s.ListInboxAttention(t.Context(), "workspace", 100, "")
	require.NoError(t, err)
	require.Len(t, initial.Tasks, 60)
	wake := s.now().Add(time.Hour)
	sidecars := make(inboxAttentionSidecarRows, 0, len(initial.Tasks))
	for _, task := range initial.Tasks {
		sidecars = append(sidecars, taskmodels.InboxItemSidecar{
			UserID: "user-a", WorkspaceID: "workspace", Kind: taskmodels.InboxItemKindPullRequest,
			Key: task.TaskID, Revision: task.Revision, State: taskmodels.InboxItemSidecarSnoozed, SnoozeUntil: &wake,
		})
	}
	s.inboxItemSidecarReader = sidecars

	hidden, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "hidden", 50, "")
	require.NoError(t, err)
	require.Len(t, hidden.Tasks, 50)
	require.Equal(t, 60, hidden.HiddenTotal)
	require.True(t, hidden.HasMore)
	require.NotNil(t, hidden.NextWakeAt)
	require.Equal(t, wake, *hidden.NextWakeAt)

	visible, err := s.ListInboxAttentionForUser(t.Context(), "workspace", "user-a", "needs-you", 50, "")
	require.NoError(t, err)
	require.Empty(t, visible.Tasks)
	require.Equal(t, 60, visible.HiddenTotal)
	boot, err := s.ListInboxAttentionForBootUser(t.Context(), "workspace", "user-a")
	require.NoError(t, err)
	require.Zero(t, boot.Count)
}

func TestListVisibleInboxAttentionTaskIDsCoversEveryPage(t *testing.T) {
	s, tasks := newInboxTestService(t)
	ids := []string{"no-pull-request"}
	for i := 1; i <= 60; i++ {
		id := fmt.Sprintf("task-%02d", i)
		ids = append(ids, id)
		seedInboxTestPR(t, s, tasks, id, i)
	}
	page, err := s.ListInboxAttention(t.Context(), "workspace", 50, "")
	require.NoError(t, err)
	require.True(t, page.HasMore)
	wake := s.now().Add(time.Hour)
	s.inboxItemSidecarReader = inboxAttentionSidecarRows{{
		UserID: "user-a", WorkspaceID: "workspace", Kind: taskmodels.InboxItemKindPullRequest,
		Key: "task-01", Revision: page.Tasks[0].Revision, State: taskmodels.InboxItemSidecarSnoozed, SnoozeUntil: &wake,
	}}
	visible, err := s.ListVisibleInboxAttentionTaskIDs(t.Context(), "workspace", "user-a", ids)
	require.NoError(t, err)
	require.Len(t, visible, 59)
	require.Contains(t, visible, "task-60")
	require.NotContains(t, visible, "task-01", "a snoozed pull request is not in Needs you")
	require.NotContains(t, visible, "no-pull-request")
	other, err := s.ListVisibleInboxAttentionTaskIDs(t.Context(), "workspace", "user-b", ids)
	require.NoError(t, err)
	require.Len(t, other, 60)

	s.SetInboxTaskReader(nil)
	_, err = s.ListVisibleInboxAttentionTaskIDs(t.Context(), "workspace", "user-a", ids)
	require.Error(t, err)
}

func TestInboxAttentionRevisionTracksHeadAndReasons(t *testing.T) {
	parts := []inboxPRRevisionPart{{Host: "github.com", Owner: "acme", Repo: "app", Number: 1, HeadSHA: "head-a", Reasons: []string{"review_requested", "checks_failed"}}}
	first := inboxAttentionRevision(parts)
	reordered := []inboxPRRevisionPart{{Host: "github.com", Owner: "acme", Repo: "app", Number: 1, HeadSHA: "head-a", Reasons: []string{"checks_failed", "review_requested"}}}
	require.Equal(t, first, inboxAttentionRevision(reordered), "reason ordering must not change revision")
	reordered[0].HeadSHA = "head-b"
	require.NotEqual(t, first, inboxAttentionRevision(reordered), "a new head must invalidate hidden state")
	reordered[0].HeadSHA = "head-a"
	reordered[0].Reasons = []string{"checks_failed"}
	require.NotEqual(t, first, inboxAttentionRevision(reordered), "a changed attention reason must invalidate hidden state")
}

func TestResolveInboxAttentionItemReturnsCurrentRevision(t *testing.T) {
	s, tasks := newInboxTestService(t)
	pr := seedInboxTestPR(t, s, tasks, "task", 1)
	page, err := s.ListInboxAttention(t.Context(), "workspace", 10, "")
	require.NoError(t, err)
	require.Len(t, page.Tasks, 1)
	require.NotEmpty(t, page.Tasks[0].Revision)
	revision, available, err := s.ResolveInboxAttentionItem(t.Context(), "workspace", "task")
	require.NoError(t, err)
	require.Truef(t, available, "page revision=%q resolved revision=%q", page.Tasks[0].Revision, revision)
	require.Equal(t, page.Tasks[0].Revision, revision)

	updateInboxAttentionPRHead(t, s, pr.ID, "new-head")
	updatedPage, err := s.ListInboxAttention(t.Context(), "workspace", 10, "")
	require.NoError(t, err)
	require.Len(t, updatedPage.Tasks, 1, "updated evidence should retain the attention row")
	updated, available, err := s.ResolveInboxAttentionItem(t.Context(), "workspace", "task")
	require.NoError(t, err)
	require.Truef(t, available, "updated page revision=%q resolved revision=%q", updatedPage.Tasks[0].Revision, updated)
	require.Equal(t, updatedPage.Tasks[0].Revision, updated)
	require.NotEqual(t, revision, updated)
}
