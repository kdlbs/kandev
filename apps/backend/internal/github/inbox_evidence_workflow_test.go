package github

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestInboxEvidenceWorkflowIndependentOfBase(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	status := &PRStatus{PR: &PR{HeadSHA: "head", BaseBranch: "main", BaseSHA: "base", baseEvidenceUnavailable: true, ObservedAt: at.Add(time.Minute)}, WorkflowAttentionPopulated: true, WorkflowAttention: &WorkflowAttention{State: WorkflowAttentionApprovalRequired, HeadSHA: "head", ObservedAt: at}}
	row := &TaskPR{HeadSHA: "head", BaseBranch: "main"}
	row.InboxEvidence = resolveTaskPRInboxEvidence(context.Background(), row, status, "head")
	require.Nil(t, row.InboxEvidence.Mergeability)
	require.NotNil(t, row.InboxEvidence.Workflow, "CLI base uncertainty must not discard Actions provenance")
	require.Equal(t, at, row.InboxEvidence.Workflow.ObservedAt)
	require.Empty(t, row.InboxEvidence.Workflow.BaseSHA)
	status.PR.BaseBranch = "release"
	status.PR.BaseSHA = "other"
	status.WorkflowAttentionPopulated = false
	row.InboxEvidence = resolveTaskPRInboxEvidence(context.Background(), row, status, "head")
	row.BaseBranch = "release"
	require.True(t, row.InboxEvidence.Workflow.Applicable(row, ""), "same-head Actions observation remains applicable after retarget")
	status.WorkflowAttentionPopulated = true
	status.WorkflowAttention = workflowAttentionUnknown("head")
	row.InboxEvidence = resolveTaskPRInboxEvidence(context.Background(), row, status, "head")
	require.True(t, row.InboxEvidence.Workflow.Stale)
	require.Equal(t, at, row.InboxEvidence.Workflow.ObservedAt)
	status.PR.HeadSHA = "successor"
	row.InboxEvidence = resolveTaskPRInboxEvidence(context.Background(), row, status, "successor")
	require.Nil(t, row.InboxEvidence.Workflow, "new head cannot inherit Actions provenance")
}

func TestInboxEvidenceWorkflowDirectWriterPrincipalAndNoChange(t *testing.T) {
	service, _ := newInboxTestService(t)
	store := service.store
	service.resolver.connections = store
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "workflow-task", WorkspaceID: "workspace", Owner: "acme", Repo: "widget", PRNumber: 7, HeadSHA: "head", State: "open", CreatedAt: at}
	require.NoError(t, store.CreateTaskPR(context.Background(), row))
	attention := &WorkflowAttention{State: WorkflowAttentionApprovalRequired, HeadSHA: "head", ObservedAt: at}
	ctx := withGitHubOperationFence(context.Background(), service, "workspace", &resolvedServiceClient{CacheScope: "first", credential: &ResolvedCredential{WorkspaceCredentialGeneration: 1, GitHubHost: defaultGitHubHost}})
	got, changed, err := store.UpdateTaskPRWorkflowAttention(ctx, row.TaskID, "", 7, "head", attention)
	require.NoError(t, err)
	require.True(t, changed)
	require.NotNil(t, got)
	require.NotNil(t, got.InboxEvidence)
	require.NotNil(t, got.InboxEvidence.Workflow)
	firstFingerprint := got.InboxEvidence.Workflow.ConnectionFingerprint
	require.True(t, workflowAttentionPublicationNeeded(nil, &WorkflowAttention{State: WorkflowAttentionUnknown}, got), "Inbox provenance changes must publish even without a prior badge")
	require.False(t, workflowAttentionPublicationNeeded(nil, &WorkflowAttention{State: WorkflowAttentionUnknown}, nil))
	require.NotEmpty(t, firstFingerprint)
	require.Equal(t, inboxEvidenceScope(ctx), got.InboxEvidence.Workflow.Scope)
	require.NoError(t, store.UpsertWorkspaceConnection(context.Background(), &WorkspaceConnection{WorkspaceID: "workspace", GitHubHost: defaultGitHubHost, Source: ConnectionSourcePAT, Login: "test-user", Status: ConnectionStatusActive, CredentialGeneration: 2}))
	ctx = withGitHubOperationFence(context.Background(), service, "workspace", &resolvedServiceClient{CacheScope: "second", credential: &ResolvedCredential{WorkspaceCredentialGeneration: 2, GitHubHost: defaultGitHubHost}})
	got, changed, err = store.UpdateTaskPRWorkflowAttention(ctx, row.TaskID, "", 7, "head", attention)
	require.NoError(t, err)
	require.True(t, changed, "same Actions value under a new principal must update provenance")
	require.NotNil(t, got)
	require.NotEqual(t, firstFingerprint, got.InboxEvidence.Workflow.ConnectionFingerprint)
	require.Equal(t, inboxEvidenceScope(ctx), got.InboxEvidence.Workflow.Scope)
	fresh := cloneWorkflowAttention(attention)
	fresh.ObservedAt = at.Add(time.Minute)
	_, _, err = store.UpdateTaskPRWorkflowAttention(ctx, row.TaskID, "", 7, "head", fresh)
	require.NoError(t, err)
	got, err = store.GetTaskPRByID(ctx, row.ID)
	require.NoError(t, err)
	require.Equal(t, fresh.ObservedAt, got.InboxEvidence.Workflow.ObservedAt, "same semantic observation must refresh actual source time")
	_, changed, err = store.UpdateTaskPRWorkflowAttention(ctx, row.TaskID, "", 7, "head", attention)
	require.NoError(t, err)
	require.False(t, changed, "older same-head workflow observation must not overwrite")
	retained, err := store.GetTaskPRByID(ctx, row.ID)
	require.NoError(t, err)
	require.Equal(t, fresh.ObservedAt, retained.WorkflowAttention.ObservedAt)
	got, changed, err = store.UpdateTaskPRWorkflowAttention(ctx, row.TaskID, "", 7, "old-head", fresh)
	require.NoError(t, err)
	require.False(t, changed)
	require.Nil(t, got)
}

func TestInboxEvidenceWorkflowPartialWriterPreservesNewerObservation(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	row := &TaskPR{TaskID: "partial", Owner: "acme", Repo: "widget", PRNumber: 8, HeadSHA: "head", State: "open", CreatedAt: at, InboxEvidence: &InboxEvidence{IdentityObservedAt: at}}
	require.NoError(t, store.CreateTaskPR(ctx, row))
	partial, err := store.GetTaskPRByID(ctx, row.ID)
	require.NoError(t, err)
	attention := &WorkflowAttention{State: WorkflowAttentionApprovalRequired, HeadSHA: "head", ObservedAt: at.Add(time.Minute)}
	_, _, err = store.UpdateTaskPRWorkflowAttention(ctx, row.TaskID, "", 8, "head", attention)
	require.NoError(t, err)
	require.NoError(t, store.UpdateTaskPR(ctx, partial))
	got, err := store.GetTaskPRByID(ctx, row.ID)
	require.NoError(t, err)
	require.NotNil(t, got.InboxEvidence.Workflow, "a partial status prepared before the Actions phase must retain its newer observation")
	require.NotNil(t, got.WorkflowAttention)
	require.Equal(t, WorkflowAttentionApprovalRequired, got.WorkflowAttention.State)
}
