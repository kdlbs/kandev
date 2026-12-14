package backendapp

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	"github.com/stretchr/testify/require"
)

func TestMaintainersAuthorAndDeliverProvisionedCredentials(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	f.h.taskSvc.SetExecutorIdentityResolver(func(_ context.Context, id string) (authn.Identity, bool) {
		return authn.Identity{UserID: id, Role: authn.RoleMember}, id == "owner" || id == "maintainer-a" || id == "maintainer-b"
	})
	for _, user := range []string{"maintainer-a", "maintainer-b"} {
		require.NoError(t, f.h.taskRepo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: "shared-mcp-workspace", UserID: user, Role: "maintainer", AddedBy: "owner"}))
	}
	service, _ := backgroundSlotServices(t, f)
	definitions := make(map[string]*automation.Automation)
	for i, user := range []string{"maintainer-a", "maintainer-b"} {
		definition := saveMaintainerAutomation(t, f, service, user)
		definitions[user] = definition
		peer := "maintainer-b"
		if user == peer {
			peer = "maintainer-a"
		}
		result, err := service.FireTrigger(sharedMCPContext(peer), definition.ID, "", automation.TriggerTypeManual, nil, automation.DedupBinding{})
		require.NoError(t, err)
		require.NotEmpty(t, result.RunID)
		run := awaitMaintainerAutomationRun(t, service, result.RunID)
		require.NotEmpty(t, run.TaskID)
		require.NotEmpty(t, run.SessionID)
		require.Empty(t, run.ProtectedCreatorUserID)
		require.Eventually(t, func() bool { return f.backend.CreateCount() == i+1 }, 5*time.Second, 20*time.Millisecond)
		assertMaintainerCredentialDelivery(t, f, run, user)
	}
	var personal int
	require.NoError(t, f.h.db.Get(&personal, `SELECT COUNT(*) FROM secrets WHERE owner_kind='user'`))
	require.Zero(t, personal)
	// The triggering maintainer remains authorized; only the saved creator loses admission.
	require.NoError(t, f.h.taskRepo.UpsertWorkspaceMember(t.Context(), &models.WorkspaceMember{WorkspaceID: "shared-mcp-workspace", UserID: "maintainer-a", Role: "viewer", AddedBy: "owner"}))
	result, err := service.FireTrigger(sharedMCPContext("maintainer-b"), definitions["maintainer-a"].ID, "", automation.TriggerTypeManual, nil, automation.DedupBinding{})
	require.NoError(t, err)
	require.NotEmpty(t, result.RunID)
	run := awaitMaintainerAutomationRun(t, service, result.RunID)
	require.Equal(t, automation.RunStatusFailed, run.Status)
	require.NotEmpty(t, run.ErrorMessage)
	require.Empty(t, run.TaskID, "demotion must reject before native task creation")
	require.Empty(t, run.SessionID)
	require.Equal(t, 2, f.backend.CreateCount(), "demoted saved creator cannot deliver another credential")
}

func saveMaintainerAutomation(t *testing.T, f *workspaceSlotRuntimeFixture, service *automation.Service, user string) *automation.Automation {
	t.Helper()
	ctx := sharedMCPContext(user)
	workflow, err := f.h.taskSvc.CreateWorkflow(ctx, &taskservice.CreateWorkflowRequest{WorkspaceID: "shared-mcp-workspace", Name: user})
	require.NoError(t, err)
	disabled := false
	definition, err := service.CreateAutomation(ctx, &automation.CreateAutomationRequest{
		WorkspaceID: "shared-mcp-workspace", Name: user, WorkflowID: workflow.ID,
		Prompt: "Check the provisioned workspace credential", AgentProfileID: f.agentProfileID, ExecutorProfileID: f.profile.ID,
		TaskMode: automation.TaskModeAutomationRun, RepositoryMode: automation.RepositoryModeNone,
		ContinuationPolicy: automation.ContinuationPolicyNewTask, MaxConcurrentRuns: 2, Enabled: &disabled,
	})
	require.NoError(t, err)
	require.NoError(t, service.EnableAutomation(ctx, definition.ID))
	saved, err := service.GetAutomation(ctx, definition.ID)
	require.NoError(t, err)
	require.Equal(t, user, saved.CreatedByUserID)
	require.Equal(t, workflow.ID, saved.WorkflowID)
	require.Empty(t, saved.CredentialChoices)
	require.Error(t, f.h.taskSvc.DeleteWorkspace(ctx, "shared-mcp-workspace"))
	return saved
}

func awaitMaintainerAutomationRun(t *testing.T, service *automation.Service, id string) *automation.AutomationRun {
	t.Helper()
	var run *automation.AutomationRun
	require.Eventually(t, func() bool {
		var err error
		run, err = service.GetRun(sharedMCPContext("owner"), id)
		return err == nil && run != nil && (run.SessionID != "" || run.Status == automation.RunStatusFailed)
	}, 10*time.Second, 20*time.Millisecond)
	return run
}

func assertMaintainerCredentialDelivery(t *testing.T, f *workspaceSlotRuntimeFixture, run *automation.AutomationRun, creator string) {
	t.Helper()
	ctx := t.Context()
	task, err := f.h.taskRepo.GetTask(ctx, run.TaskID)
	require.NoError(t, err)
	require.Equal(t, run.AutomationID, task.Metadata["automation_id"])
	require.Equal(t, run.ID, task.Metadata[models.MetaKeyAutomationRunID])
	actor, err := f.h.taskRepo.GetTaskExecutorActor(ctx, run.TaskID)
	require.NoError(t, err)
	require.Equal(t, creator, actor)
	session, err := f.h.taskRepo.GetTaskSession(ctx, run.SessionID)
	require.NoError(t, err)
	require.Equal(t, run.TaskID, session.TaskID)
	require.Equal(t, f.agentProfileID, session.AgentProfileID)
	require.Equal(t, f.profile.ID, session.ExecutorProfileID)
	snapshot, ok := f.backend.SnapshotForSession(run.SessionID)
	require.True(t, ok)
	require.Equal(t, "shared-mcp-private-value", snapshot.env["TEAM_TOKEN"])
	uses, err := f.store.(secrets.SharedSecretStore).SharedSecretUsesForTask(ctx, run.TaskID)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, f.secretID, uses[0].SecretID)
	require.Equal(t, creator, uses[0].ActorUserID)
	require.Equal(t, run.ID, uses[0].AutomationRunID)
	require.Equal(t, run.SessionID, uses[0].SessionID)
	require.NoError(t, f.h.taskSvc.AuthorizeTaskPromptScope(sharedMCPContext("maintainer-a"), run.TaskID))
}
