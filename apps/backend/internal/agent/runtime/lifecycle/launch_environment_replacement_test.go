package lifecycle

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
)

func TestReplacementResumeKeepsVerifiedDifferenceWithoutCertifying(t *testing.T) {
	f := newSlotTestFixture(t)
	first := f.createShared("first", "synthetic-one")
	second := f.createShared("second", "synthetic-two")
	f.bindSlot(f.profile, "REVIEW_KEY", "review", "ws-1", first)
	f.launch("execution-1")
	f.setBinding("ws-1", "review", second)
	changed := []runtimeenv.KeyChange{{Key: "REVIEW_KEY", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseDefinition}}

	f.setCurrentExecution("execution-2")
	ctx := f.contextFor("launcher")
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
		WorkspaceID: f.task.WorkspaceID, PreviousExecutionID: "execution-1",
		EnvironmentDefinitions: executorProfileEnvironmentDefinitionsFromProfile(f.profile),
	}
	_, err := f.manager.resolveStrictEnvironment(ctx, "execution-2", req, &testAgent{id: "test-agent", enabled: true}, f.agent)
	require.NoError(t, err)
	execution := f.resumedExecution("execution-2", false)
	f.manager.persistLaunchEnvironmentRecord(ctx, execution, req.launchEnvironmentRecord)
	f.manager.persistResumedLaunchEnvironmentRecord(ctx, execution, req.PreviousExecutionID)

	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded, "a verified difference survives a replacement resume")
	require.Equal(t, changed, changes)

	f.setBinding("ws-1", "review", first)
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.False(t, recorded, "a carried baseline never verifies a match")
	require.Empty(t, changes)
	status, err := f.manager.TaskEnvironmentPendingStatus(f.contextFor("viewer"), "session-1", f.pendingRequest())
	require.NoError(t, err)
	require.True(t, status.Untracked, "only a new launch can verify a match again")
}

func TestPendingStatusSeparatesUntrackedFromUncomparable(t *testing.T) {
	f := newSlotTestFixture(t)
	target := f.createShared("target", "synthetic-one")
	f.bindSlot(f.profile, "REVIEW_KEY", "review", "ws-1", target)
	viewer := f.contextFor("viewer")

	status, err := f.manager.TaskEnvironmentPendingStatus(viewer, "session-1", f.pendingRequest())
	require.NoError(t, err)
	require.Equal(t, TaskEnvironmentPendingResult{Untracked: true}, status, "no launch record")

	f.launch("execution-1")
	f.setBinding("ws-1", "review", "")
	status, err = f.manager.TaskEnvironmentPendingStatus(viewer, "session-1", f.pendingRequest())
	require.NoError(t, err)
	require.Equal(t, TaskEnvironmentPendingResult{}, status, "an unbound slot can change on retry")
}

func TestWorkspaceExecutionKeepsVerifiedDifferenceWithoutCertifying(t *testing.T) {
	for _, tc := range []struct {
		name          string
		predecessor   string
		environmentID string
		wantCarried   bool
	}{
		{name: "same environment", predecessor: "execution-1", environmentID: "environment-1", wantCarried: true},
		{name: "other predecessor", predecessor: "execution-x", environmentID: "environment-1"},
		{name: "other environment", predecessor: "execution-1", environmentID: "environment-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, reader, _, req := launchRecordManager(t)
			recordLaunch(t, m, req)
			original := reader.repositories["repo-web"].SecretBindings
			reader.repositories["repo-web"].SecretBindings = []models.RepositorySecretBinding{{Key: "API_URL", SecretID: "s1"}}
			m.launchEnvironmentStore.(*memoryLaunchEnvironmentStore).currentExecutionIDs["session-1"] = "workspace-2"
			m.runningWriter.(*launchFreshnessRunningReader).running.AgentExecutionID = "workspace-2"

			workspace := &AgentExecution{ID: "workspace-2", SessionID: "session-1", TaskEnvironmentID: tc.environmentID}
			m.carryLaunchEnvironmentRecordToWorkspace(context.Background(), workspace, tc.predecessor)

			changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
			if err != nil || recorded != tc.wantCarried || (tc.wantCarried && len(changes) != 1) {
				t.Fatalf("pending after workspace execution: changes=%v recorded=%v err=%v, want carried=%v", changes, recorded, err, tc.wantCarried)
			}
			reader.repositories["repo-web"].SecretBindings = original
			if _, recorded, _ := m.TaskEnvironmentPending(context.Background(), "session-1", req); recorded {
				t.Fatal("a carried baseline verified a match")
			}
		})
	}
}
