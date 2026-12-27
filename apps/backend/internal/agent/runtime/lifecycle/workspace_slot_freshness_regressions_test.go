package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
)

func resumedExecutionForTest(workspaceID, executionID, environmentID string, retainedProcess bool) *AgentExecution {
	instance := &ExecutorInstance{
		InstanceID: executionID, TaskID: "task-1", SessionID: "session-1",
		Metadata: map[string]interface{}{MetadataKeyReuseExistingProcess: retainedProcess},
	}
	return instance.ToAgentExecution(&ExecutorCreateRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: environmentID,
		WorkspaceID: workspaceID,
	})
}

func TestPersistResumedLaunchEnvironmentRecordCarriesOnlyMatchingBaseline(t *testing.T) {
	record, err := runtimeenv.NewLaunchRecord([]runtimeenv.Definition{
		{Key: "TOKEN", Literal: "value", Origin: runtimeenv.OriginExecutorProfile},
	}, nil, nil)
	require.NoError(t, err)
	record.ExecutionID = "execution-old"
	record.EnvironmentID = "environment-1"
	record.LaunchUserID = "launcher"
	record.AutomationRunID = "run-1"
	encoded, err := json.Marshal(record)
	require.NoError(t, err)
	store := &memoryLaunchEnvironmentStore{
		records:             map[string][]byte{"session-1": encoded},
		currentExecutionIDs: map[string]string{"session-1": "execution-new"},
	}
	m := &Manager{launchEnvironmentStore: store}

	replacement := resumedExecutionForTest("ws-1", "execution-new", "environment-1", false)
	m.persistResumedLaunchEnvironmentRecord(context.Background(), replacement, "execution-old")
	require.Equal(t, encoded, store.records["session-1"])

	retained := resumedExecutionForTest("ws-1", "execution-new", "environment-1", true)
	m.persistResumedLaunchEnvironmentRecord(context.Background(), retained, "execution-other")
	require.Equal(t, encoded, store.records["session-1"])

	otherEnvironment := resumedExecutionForTest("ws-1", "execution-new", "environment-2", true)
	m.persistResumedLaunchEnvironmentRecord(context.Background(), otherEnvironment, "execution-old")
	require.Equal(t, encoded, store.records["session-1"])

	m.persistResumedLaunchEnvironmentRecord(context.Background(), retained, "execution-old")
	var resumed runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(store.records["session-1"], &resumed))
	want := record
	want.ExecutionID = "execution-new"
	require.Equal(t, want, resumed)
}

func TestTaskEnvironmentPendingReplacementResumeRecordsDeliveredValues(t *testing.T) {
	for _, tc := range []struct {
		executorType string
		recorded     bool
	}{
		{executorType: "worktree", recorded: true},
		{executorType: "local_docker", recorded: false},
	} {
		t.Run(tc.executorType, func(t *testing.T) {
			f := newSlotTestFixture(t)
			first := f.createShared("first", "synthetic-one")
			second := f.createShared("second", "synthetic-two")
			f.bindSlot(f.profile, "REVIEW_KEY", "review", "ws-1", first)
			_, env := f.launch("execution-1")
			require.Equal(t, "synthetic-one", env["REVIEW_KEY"])

			f.setBinding("ws-1", "review", second)
			f.setCurrentExecution("execution-2")
			ctx := f.contextFor("launcher")
			req := &LaunchRequest{
				TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
				WorkspaceID: f.task.WorkspaceID, PreviousExecutionID: "execution-1", ExecutorType: tc.executorType,
				EnvironmentDefinitions: executorProfileEnvironmentDefinitionsFromProfile(f.profile),
			}
			resolved, err := f.manager.resolveStrictEnvironment(ctx, "execution-2", req, &testAgent{id: "test-agent", enabled: true}, f.agent)
			require.NoError(t, err)
			require.Equal(t, "synthetic-two", resolved["REVIEW_KEY"])
			execution := f.resumedExecution("execution-2", false)
			f.manager.persistStartedLaunchEnvironmentRecord(ctx, execution, req.launchEnvironmentRecord, req.PreviousExecutionID)

			changes, recorded, err := f.pending(f.contextFor("viewer"))
			require.NoError(t, err)
			require.Equal(t, tc.recorded, recorded, "only a resume that delivers the values can certify them")
			require.Empty(t, changes)

			f.setBinding("ws-1", "review", first)
			changes, recorded, err = f.pending(f.contextFor("viewer"))
			require.NoError(t, err)
			require.Equal(t, tc.recorded, recorded)
			if tc.recorded {
				require.Equal(t, []runtimeenv.KeyChange{{
					Key: "REVIEW_KEY", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseDefinition,
				}}, changes, "a change after the resume is detected against the delivered values")
			} else {
				require.Empty(t, changes)
			}
		})
	}
}

func TestTaskEnvironmentPendingRetainedProcessResumeKeepsOldBaseline(t *testing.T) {
	f := newSlotTestFixture(t)
	first := f.createShared("first", "synthetic-one")
	second := f.createShared("second", "synthetic-two")
	f.bindSlot(f.profile, "REVIEW_KEY", "review", "ws-1", first)
	f.launch("execution-1")

	f.setBinding("ws-1", "review", second)
	f.setCurrentExecution("execution-2")
	ctx := f.contextFor("launcher")
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
		WorkspaceID: f.task.WorkspaceID, PreviousExecutionID: "execution-1",
		EnvironmentDefinitions: executorProfileEnvironmentDefinitionsFromProfile(f.profile),
	}
	resolved, err := f.manager.resolveStrictEnvironment(ctx, "execution-2", req, &testAgent{id: "test-agent", enabled: true}, f.agent)
	require.NoError(t, err)
	require.Equal(t, "synthetic-two", resolved["REVIEW_KEY"])
	execution := f.resumedExecution("execution-2", true)
	f.manager.persistStartedLaunchEnvironmentRecord(ctx, execution, req.launchEnvironmentRecord, req.PreviousExecutionID)

	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{
		Key: "REVIEW_KEY", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseDefinition,
	}}, changes)

	f.setBinding("ws-1", "review", first)
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Empty(t, changes)
}

func TestTaskEnvironmentPendingIgnoresUnusedIndexedGitSlot(t *testing.T) {
	f := newSlotTestFixture(t)
	targetID := f.createShared("indexed-target", "value-1")
	f.profile.EnvVars = []models.ProfileEnvVar{
		{Key: "GIT_CONFIG_COUNT", Value: "0"},
		{Key: "GIT_CONFIG_KEY_0", Value: "http.version"},
		{Key: "GIT_CONFIG_VALUE_0", WorkspaceSecretSlotID: "slot-indexed"},
	}
	f.bindings["ws-1|slot-indexed"] = targetID
	f.launch("execution-1")
	require.Zero(t, f.lookupCount("ws-1", "slot-indexed"))

	var record runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(f.records.records["session-1"], &record))
	_, tracked := record.Keys["GIT_CONFIG_VALUE_0"]
	require.False(t, tracked)

	f.resetLookups()
	f.rotateShared(targetID, "value-2")
	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Empty(t, changes)
	require.Zero(t, f.lookupCount("ws-1", "slot-indexed"))

	f.setBinding("ws-1", "slot-indexed", "")
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Empty(t, changes)
	require.Zero(t, f.lookupCount("ws-1", "slot-indexed"))
}

func TestTaskEnvironmentPendingTracksIncludedIndexedGitSlot(t *testing.T) {
	f := newSlotTestFixture(t)
	targetID := f.createShared("indexed-target", "value-1")
	f.profile.EnvVars = []models.ProfileEnvVar{
		{Key: "GIT_CONFIG_COUNT", Value: "1"},
		{Key: "GIT_CONFIG_KEY_0", Value: "http.version"},
		{Key: "GIT_CONFIG_VALUE_0", WorkspaceSecretSlotID: "slot-indexed"},
	}
	f.bindings["ws-1|slot-indexed"] = targetID
	f.launch("execution-1")

	var record runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(f.records.records["session-1"], &record))
	_, tracked := record.Keys["GIT_CONFIG_VALUE_0"]
	require.True(t, tracked)

	f.resetLookups()
	f.rotateShared(targetID, "value-2")
	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{
		Key: "GIT_CONFIG_VALUE_0", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue,
	}}, changes)
	require.Equal(t, 2, f.lookupCount("ws-1", "slot-indexed"))

	f.setBinding("ws-1", "slot-indexed", "")
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.False(t, recorded)
	require.Empty(t, changes)
}

func TestTaskEnvironmentPendingReadmitsSessionProfileSelection(t *testing.T) {
	f := newSlotTestFixture(t)
	sharedID := f.createShared("slot-shared", "value-1")
	f.bindSlot(f.profile, "TEAM_TOKEN", "slot-team", "ws-1", sharedID)
	f.launch("execution-1")

	denied := errors.New("reassigned profile is not admitted")
	var calls []string
	f.manager.SetExecutorAdmission(func(ctx context.Context, sessionID, executorID, profileID string) (context.Context, error) {
		require.True(t, models.ReadOnlyExecutorAdmissionFromContext(ctx))
		calls = append(calls, profileID)
		if profileID == "exec-reassigned" {
			return ctx, denied
		}
		f.session.ExecutorProfileID = "exec-reassigned"
		return ctx, nil
	})

	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.ErrorIs(t, err, denied)
	require.False(t, recorded)
	require.Empty(t, changes)
	require.Equal(t, []string{"exec-1", "exec-reassigned"}, calls)
	require.Empty(t, f.reader.profileArgs)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
}
