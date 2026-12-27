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

func TestSandboxResumeRecordsBaselineOnlyForReplacementCompute(t *testing.T) {
	f := newSlotTestFixture(t)
	first := f.createShared("first", "synthetic-one")
	second := f.createShared("second", "synthetic-two")
	f.bindSlot(f.profile, "REVIEW_KEY", "review", "ws-1", first)
	f.launch("execution-1")
	resume := func(previousID, executionID string, provisioned bool) {
		t.Helper()
		f.setCurrentExecution(executionID)
		ctx := f.contextFor("launcher")
		req := &LaunchRequest{
			TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
			WorkspaceID: f.task.WorkspaceID, PreviousExecutionID: previousID,
			ExecutorType:           string(models.ExecutorTypeKubernetes),
			EnvironmentDefinitions: executorProfileEnvironmentDefinitionsFromProfile(f.profile),
		}
		_, err := f.manager.resolveStrictEnvironment(ctx, executionID, req, &testAgent{id: "test-agent", enabled: true}, f.agent)
		require.NoError(t, err)
		instance := &ExecutorInstance{
			InstanceID: executionID, TaskID: "task-1", SessionID: "session-1", ProvisionedEnvironment: provisioned,
		}
		execution := instance.ToAgentExecution(&ExecutorCreateRequest{
			TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1", WorkspaceID: f.task.WorkspaceID,
		})
		f.manager.recordLaunchEnvironment(ctx, execution, req)
	}

	// A reset leaves the environment row and no launch record.
	delete(f.records.records, "session-1")
	f.setBinding("ws-1", "review", second)
	resume("execution-1", "execution-2", true)
	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded, "replacement compute starts tracking")
	require.Empty(t, changes)

	f.setBinding("ws-1", "review", first)
	resume("execution-2", "execution-3", false)
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Len(t, changes, 1, "a resume on the same compute keeps the earlier baseline")
}

// replacedExecutionReader reports another execution once the admitted one was read.
type replacedExecutionReader struct {
	ExecutorRunningWriter
	admitted *models.ExecutorRunning
	reads    int
}

func (r *replacedExecutionReader) GetExecutorRunningBySessionID(context.Context, string) (*models.ExecutorRunning, error) {
	r.reads++
	running := *r.admitted
	if r.reads > 1 {
		running.AgentExecutionID = "execution-newer"
	}
	return &running, nil
}

func TestPendingStatusOfReplacedExecutionIsInconclusive(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	running := m.runningWriter.(*launchFreshnessRunningReader)
	m.launchEnvironmentStore.(*memoryLaunchEnvironmentStore).currentExecutionIDs["session-1"] = "execution-2"
	running.running.AgentExecutionID = "execution-2"
	m.persistResumedLaunchEnvironmentRecord(context.Background(), resumedExecutionForTest("", "execution-2", req.TaskEnvironmentID, false), "execution-1")
	status, err := m.TaskEnvironmentPendingStatus(context.Background(), "session-1", req)
	require.NoError(t, err)
	require.True(t, status.Untracked, "the carried record has no differences")

	reader := &replacedExecutionReader{admitted: running.running}
	m.runningWriter = reader
	status, err = m.TaskEnvironmentPendingStatus(context.Background(), "session-1", req)
	require.NoError(t, err)
	require.Greater(t, reader.reads, 1)
	require.Equal(t, TaskEnvironmentPendingResult{}, status, "an answer for a replaced execution is not final")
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
