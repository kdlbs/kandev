package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

type memoryLaunchEnvironmentStore struct {
	records             map[string][]byte
	currentExecutionIDs map[string]string
	putErr              error
}

func (s *memoryLaunchEnvironmentStore) PutSessionLaunchEnvironment(_ context.Context, sessionID, executionID string, record []byte) (bool, error) {
	if s.putErr != nil {
		return false, s.putErr
	}
	if s.currentExecutionIDs[sessionID] != executionID {
		return false, nil
	}
	s.records[sessionID] = record
	return true, nil
}

func (s *memoryLaunchEnvironmentStore) GetSessionLaunchEnvironment(_ context.Context, sessionID string) ([]byte, bool, error) {
	record, ok := s.records[sessionID]
	return record, ok, nil
}

type revisionSecretStore struct {
	secrets.SecretStore
	revisions map[string]string
}

func (s *revisionSecretStore) ValueRevisions(_ context.Context, ids []string) (map[string]string, error) {
	result := make(map[string]string, len(ids))
	for _, id := range ids {
		result[id] = s.revisions[id]
	}
	return result, nil
}

func launchRecordManager(t *testing.T) (*Manager, *recoveryEnvironmentReader, *revisionSecretStore, TaskEnvironmentConflictRequest) {
	t.Helper()
	reader := newConflictReader()
	reader.repositories["repo-api"].SecretBindings = []models.RepositorySecretBinding{{Key: "NPM_TOKEN", SecretID: "s1"}}
	reader.repositories["repo-web"].SecretBindings = []models.RepositorySecretBinding{{Key: "API_URL", SecretID: "s2"}}
	store := &revisionSecretStore{revisions: map[string]string{"s1": "r1", "s2": "r1"}}
	m := &Manager{
		executorProfileReader: reader,
		secretStore:           store,
		launchEnvironmentStore: &memoryLaunchEnvironmentStore{
			records: map[string][]byte{}, currentExecutionIDs: map[string]string{"session-1": "execution-1"},
		},
		runningWriter: &launchFreshnessRunningReader{running: &models.ExecutorRunning{
			SessionID: "session-1", TaskID: "task-1", AgentExecutionID: "execution-1",
		}},
	}
	req := TaskEnvironmentConflictRequest{
		SessionID: "session-1", TaskID: "task-1", TaskEnvironmentID: "environment-1",
		WorkspaceID: "ws-1", ExecutorProfileID: "exec-1",
	}
	return m, reader, store, req
}

func recordLaunch(t *testing.T, m *Manager, req TaskEnvironmentConflictRequest) {
	t.Helper()
	ctx := context.Background()
	definitions, err := m.taskEnvironmentDefinitions(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	definitions = append(definitions, runtimeenv.Definition{Key: "KANDEV_TASK_ID", Literal: "task-1", Origin: runtimeenv.OriginManagedRuntime})
	launch := &LaunchRequest{
		SessionID: "session-1", TaskEnvironmentID: req.TaskEnvironmentID, EnvironmentDefinitions: definitions,
	}
	const executionID = "execution-1"
	execution := &AgentExecution{ID: executionID, SessionID: launch.SessionID, TaskEnvironmentID: launch.TaskEnvironmentID}
	m.persistLaunchEnvironmentRecord(ctx, execution, m.newLaunchEnvironmentRecord(ctx, executionID, launch, nil, nil))
}

// TaskEnvironmentPending is the comparison part of the pending status.
func (m *Manager) TaskEnvironmentPending(ctx context.Context, sessionID string, req TaskEnvironmentConflictRequest) ([]runtimeenv.KeyChange, bool, error) {
	result, err := m.TaskEnvironmentPendingStatus(ctx, sessionID, req)
	return result.Changes, result.Recorded, err
}

func pendingKeys(t *testing.T, m *Manager, req TaskEnvironmentConflictRequest) map[string]string {
	t.Helper()
	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err != nil || !recorded {
		t.Fatalf("pending: recorded=%v err=%v", recorded, err)
	}
	keys := make(map[string]string, len(changes))
	for _, change := range changes {
		keys[change.Key] = change.Change
		if change.Cause != "" {
			keys[change.Key] += ":" + change.Cause
		}
	}
	return keys
}

func TestTaskEnvironmentPendingTracksChangesSinceLaunch(t *testing.T) {
	m, reader, store, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	if keys := pendingKeys(t, m, req); len(keys) != 0 {
		t.Fatalf("pending right after launch = %v, want none", keys)
	}

	store.revisions["s1"] = "r2"
	reader.repositories["repo-web"].SecretBindings = nil
	reader.profiles["exec-1"].EnvVars = append(reader.profiles["exec-1"].EnvVars, models.ProfileEnvVar{Key: "LOG_LEVEL", Value: "debug"})
	keys := pendingKeys(t, m, req)
	want := map[string]string{"NPM_TOKEN": runtimeenv.KeyChanged + ":" + runtimeenv.CauseSecretValue, "API_URL": runtimeenv.KeyRemoved, "LOG_LEVEL": runtimeenv.KeyAdded}
	if len(keys) != len(want) {
		t.Fatalf("pending = %v, want %v", keys, want)
	}
	for key, change := range want {
		if keys[key] != change {
			t.Fatalf("pending = %v, want %v", keys, want)
		}
	}

	store.revisions["s1"] = "r1"
	reader.repositories["repo-web"].SecretBindings = []models.RepositorySecretBinding{{Key: "API_URL", SecretID: "s2"}}
	reader.profiles["exec-1"].EnvVars = reader.profiles["exec-1"].EnvVars[:1]
	if keys := pendingKeys(t, m, req); len(keys) != 0 {
		t.Fatalf("pending after revert = %v, want none", keys)
	}
}

func TestTaskEnvironmentPendingReportsDefinitionCause(t *testing.T) {
	m, reader, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	reader.repositories["repo-web"].SecretBindings = []models.RepositorySecretBinding{{Key: "API_URL", SecretID: "s1"}}
	keys := pendingKeys(t, m, req)
	if keys["API_URL"] != runtimeenv.KeyChanged+":"+runtimeenv.CauseDefinition {
		t.Fatalf("retargeted binding = %v, want changed:definition", keys)
	}
}

func TestTaskEnvironmentPendingTreatsVersionOneRecordAsAbsent(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	store := m.launchEnvironmentStore.(*memoryLaunchEnvironmentStore)
	for _, encoded := range []string{
		`{"version":1,"salt":"AA==","keys":{"API_URL":"00"}}`,
		`{"version":2,"salt":"AA==","keys":{"API_URL":"00"},"definitions":{"API_URL":"00"}}`,
		`{"version":3,"execution_id":"execution-1","environment_id":"environment-1","salt":"AA==","keys":{},"definitions":{}}`,
	} {
		store.records["session-1"] = []byte(encoded)
		if _, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req); err != nil || recorded {
			t.Fatalf("old record %s: recorded=%v err=%v, want absent", encoded, recorded, err)
		}
	}
	missingIdentity, err := json.Marshal(runtimeenv.LaunchRecord{
		Version: runtimeenv.LaunchRecordVersion, Salt: make([]byte, 32),
		Keys: map[string]string{}, Definitions: map[string]string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	store.records["session-1"] = missingIdentity
	if _, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req); err != nil || recorded {
		t.Fatalf("record without provisioning identity: recorded=%v err=%v, want absent", recorded, err)
	}
}

func TestTaskEnvironmentPendingRejectsDifferentEffectiveEnvironment(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	req.TaskEnvironmentID = "environment-parent"
	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if recorded || len(changes) != 0 {
		t.Fatalf("different effective environment: changes=%v recorded=%v, want unknown", changes, recorded)
	}
}

func TestTaskEnvironmentPendingFailedExecutionIdentityReadIsUnknown(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	m.runningWriter.(*launchFreshnessRunningReader).err = errors.New("inventory unavailable")
	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err == nil || recorded || len(changes) != 0 {
		t.Fatalf("failed identity read: changes=%v recorded=%v err=%v, want unknown error", changes, recorded, err)
	}
}

func TestTaskEnvironmentPendingRequiresMatchingProviderPolicy(t *testing.T) {
	ctx := context.Background()
	req := conflictRequest()
	req.TaskEnvironmentID = "environment-1"
	manager := newConflictManager(newConflictReader(), "claude-acp", nil)
	const executionID = "execution-1"
	manager.runningWriter = &launchFreshnessRunningReader{running: &models.ExecutorRunning{
		SessionID: req.SessionID, TaskID: req.TaskID, AgentExecutionID: executionID,
	}}
	store := &memoryLaunchEnvironmentStore{
		records: map[string][]byte{}, currentExecutionIDs: map[string]string{req.SessionID: executionID},
	}
	manager.launchEnvironmentStore = store
	inputs, err := manager.taskEnvironmentInputs(ctx, req)
	if err != nil {
		t.Fatalf("taskEnvironmentInputs(): %v", err)
	}
	oldPolicy := &runtimeenv.ProviderPolicy{Mode: runtimeenv.ProviderPolicyProxy, Keys: []string{"ANTHROPIC_API_KEY"}}
	record, err := runtimeenv.NewLaunchRecord(inputs.definitions, nil, oldPolicy)
	if err != nil {
		t.Fatalf("NewLaunchRecord(): %v", err)
	}
	record.ExecutionID = executionID
	record.EnvironmentID = req.TaskEnvironmentID
	manager.persistLaunchEnvironmentRecord(ctx, &AgentExecution{
		ID: executionID, SessionID: req.SessionID, TaskEnvironmentID: req.TaskEnvironmentID,
	}, &record)

	changes, recorded, err := manager.TaskEnvironmentPending(ctx, req.SessionID, req)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if recorded || len(changes) != 0 {
		t.Fatalf("changed provider policy: changes=%v recorded=%v, want unknown", changes, recorded)
	}

	manager.profileResolver = nil
	changes, recorded, err = manager.TaskEnvironmentPending(ctx, req.SessionID, req)
	if err == nil || recorded || len(changes) != 0 {
		t.Fatalf("missing provider policy context: changes=%v recorded=%v err=%v, want unknown error", changes, recorded, err)
	}
}

func TestTaskEnvironmentPendingWithoutRecord(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err != nil || recorded || len(changes) != 0 {
		t.Fatalf("no record: changes=%v recorded=%v err=%v", changes, recorded, err)
	}
}

type launchFreshnessRunningReader struct {
	ExecutorRunningWriter
	running *models.ExecutorRunning
	err     error
}

func (r *launchFreshnessRunningReader) GetExecutorRunningBySessionID(context.Context, string) (*models.ExecutorRunning, error) {
	return r.running, r.err
}

func TestTaskEnvironmentPendingRejectsSupersededExecutionRecord(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	current := m.runningWriter.(*launchFreshnessRunningReader)
	current.running.AgentExecutionID = "execution-b"

	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	if recorded || len(changes) != 0 {
		t.Fatalf("superseded record: changes=%v recorded=%v, want unknown", changes, recorded)
	}
}

func TestLaunchEnvironmentRecordBindsProvisioningIdentity(t *testing.T) {
	m := newTestManager(t)
	m.launchEnvironmentStore = &memoryLaunchEnvironmentStore{records: map[string][]byte{}}
	req := &LaunchRequest{
		SessionID: "session-1", TaskEnvironmentID: "environment-1",
		EnvironmentDefinitions: []runtimeenv.Definition{{Key: "API_URL", Literal: "https://example.test", Origin: runtimeenv.OriginRepositoryPrefix + "repo-1"}},
	}
	if _, err := m.resolveStrictEnvironment(context.Background(), "execution-1", req, &testAgent{id: "test-agent", enabled: true}, nil); err != nil {
		t.Fatalf("resolveStrictEnvironment(): %v", err)
	}
	encoded, err := json.Marshal(req.launchEnvironmentRecord)
	if err != nil {
		t.Fatal(err)
	}
	var identity struct {
		ExecutionID   string `json:"execution_id"`
		EnvironmentID string `json:"environment_id"`
	}
	if err := json.Unmarshal(encoded, &identity); err != nil {
		t.Fatal(err)
	}
	if identity.ExecutionID != "execution-1" || identity.EnvironmentID != "environment-1" {
		t.Fatalf("launch record identity = execution %q, environment %q", identity.ExecutionID, identity.EnvironmentID)
	}
}

func TestWarmResumeDoesNotCaptureNewLaunchBaseline(t *testing.T) {
	for _, tc := range []struct {
		name string
		req  *LaunchRequest
	}{
		{name: "previous execution", req: &LaunchRequest{PreviousExecutionID: "execution-old"}},
		{name: "native session", req: &LaunchRequest{ACPSessionID: "native-session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestManager(t)
			m.launchEnvironmentStore = &memoryLaunchEnvironmentStore{records: map[string][]byte{}}
			tc.req.SessionID = "session-1"
			tc.req.TaskEnvironmentID = "environment-1"
			tc.req.EnvironmentDefinitions = []runtimeenv.Definition{{
				Key: "API_URL", Literal: "https://example.test", Origin: runtimeenv.OriginRepositoryPrefix + "repo-1",
			}}
			if _, err := m.resolveStrictEnvironment(context.Background(), "execution-new", tc.req, &testAgent{id: "test-agent", enabled: true}, nil); err != nil {
				t.Fatalf("resolveStrictEnvironment(): %v", err)
			}
			if tc.req.launchEnvironmentRecord != nil {
				t.Fatalf("warm resume created a new launch baseline: %+v", tc.req.launchEnvironmentRecord)
			}
		})
	}
}

func TestPersistLaunchEnvironmentRecordDoesNotOverwriteNewerExecution(t *testing.T) {
	previous := []byte(`{"execution_id":"execution-b"}`)
	store := &memoryLaunchEnvironmentStore{
		records:             map[string][]byte{"session-1": previous},
		currentExecutionIDs: map[string]string{"session-1": "execution-b"},
	}
	m := &Manager{launchEnvironmentStore: store}
	record := &runtimeenv.LaunchRecord{
		Version: runtimeenv.LaunchRecordVersion, ExecutionID: "execution-a", EnvironmentID: "environment-1",
		Salt: []byte("salt"), Keys: map[string]string{}, Definitions: map[string]string{},
	}

	m.persistLaunchEnvironmentRecord(context.Background(), &AgentExecution{
		ID: "execution-a", SessionID: "session-1", TaskEnvironmentID: "environment-1",
	}, record)
	if got := string(store.records["session-1"]); got != string(previous) {
		t.Fatalf("stale execution replaced the current record: %s", got)
	}
}

func TestTaskEnvironmentPendingFailedRecordWriteRemainsUnknown(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	recordLaunch(t, m, req)
	if keys := pendingKeys(t, m, req); len(keys) != 0 {
		t.Fatalf("verified baseline before failed write = %v, want current", keys)
	}

	store := m.launchEnvironmentStore.(*memoryLaunchEnvironmentStore)
	previous := append([]byte(nil), store.records["session-1"]...)
	store.currentExecutionIDs["session-1"] = "execution-b"
	store.putErr = errors.New("database unavailable")
	m.runningWriter.(*launchFreshnessRunningReader).running.AgentExecutionID = "execution-b"
	definitions, err := m.taskEnvironmentDefinitions(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	launch := &LaunchRequest{SessionID: "session-1", TaskEnvironmentID: req.TaskEnvironmentID, EnvironmentDefinitions: definitions}
	record := m.newLaunchEnvironmentRecord(context.Background(), "execution-b", launch, nil, nil)
	m.persistLaunchEnvironmentRecord(context.Background(), &AgentExecution{
		ID: "execution-b", SessionID: "session-1", TaskEnvironmentID: req.TaskEnvironmentID,
	}, record)
	if string(store.records["session-1"]) != string(previous) {
		t.Fatal("failed write changed the previous launch record")
	}

	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err != nil {
		t.Fatalf("pending after failed record write: %v", err)
	}
	if recorded || len(changes) != 0 {
		t.Fatalf("failed record write: changes=%v recorded=%v, want unknown", changes, recorded)
	}
}

func TestTaskEnvironmentPendingSlotSelection(t *testing.T) {
	f := newSlotTestFixture(t)
	sharedA := f.createShared("slot-a", "same-value")
	sharedB := f.createShared("slot-b", "same-value")
	rotated := f.createShared("slot-rotated", "rotated-v1")
	stable := f.createShared("slot-stable", "stable-v1")
	direct := f.createGlobal("direct-key", "direct-v1")
	unrelated := f.createShared("unrelated", "unrelated-v1")
	f.bindSlot(f.profile, "SLOT_REBOUND", "slot-rebound", "ws-1", sharedA)
	f.bindSlot(f.profile, "SLOT_ROTATED", "slot-rotated", "ws-1", rotated)
	f.bindSlot(f.profile, "SLOT_STABLE", "slot-stable", "ws-1", stable)
	f.profile.EnvVars = append(f.profile.EnvVars, models.ProfileEnvVar{Key: "DIRECT_KEY", SecretID: direct})
	_, env := f.launch("execution-1")
	require.Equal(t, "same-value", env["SLOT_REBOUND"])

	f.resetLookups()
	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Empty(t, changes)
	require.Equal(t, 2, f.lookupCount("ws-1", "slot-rebound"))
	require.Equal(t, 2, f.lookupCount("ws-1", "slot-rotated"))
	require.Equal(t, 2, f.lookupCount("ws-1", "slot-stable"))
	require.Zero(t, f.lookupCount("ws-1", "unrelated"))

	// An equal-valued repoint changes the definition, not the value.
	f.setBinding("ws-1", "slot-rebound", sharedB)
	f.resetLookups()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{Key: "SLOT_REBOUND", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseDefinition}}, changes)
	require.Equal(t, 2, f.lookupCount("ws-1", "slot-rebound"))

	// Fresh provisioning records the rebound delivery.
	f.launch("execution-2")
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Empty(t, changes)

	// A same-target value write is a rotation even when the stored text is
	// identical, and an unrelated secret does not contribute evidence.
	f.resetLookups()
	f.rotateShared(sharedB, "same-value")
	f.rotateShared(unrelated, "unrelated-v2")
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{Key: "SLOT_REBOUND", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue}}, changes)
	require.Equal(t, 2, f.lookupCount("ws-1", "slot-rotated"), "only effective slot bindings are looked up")

	f.rotateShared(rotated, "rotated-v2")
	f.rotateGlobal(direct, "direct-v2")
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{
		{Key: "DIRECT_KEY", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue},
		{Key: "SLOT_REBOUND", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue},
		{Key: "SLOT_ROTATED", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue},
	}, changes)

	// Re-saving unchanged bindings contributes no change.
	f.resetLookups()
	f.setBinding("ws-1", "slot-stable", stable)
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.NotContains(t, slotChangeMap(changes), "SLOT_STABLE")

	f.launch("execution-3")
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Empty(t, changes)
}

func TestTaskEnvironmentPendingSlotTrust(t *testing.T) {
	f := newSlotTestFixture(t)
	sharedID := f.createShared("slot-shared", "shared-value")
	f.bindSlot(f.profile, "SLOT_SHARED", "slot-shared", "ws-1", sharedID)
	f.profile.EnvVars = append(f.profile.EnvVars, models.ProfileEnvVar{Key: "STABLE_KEY", Value: "fixed"})
	f.launch("execution-1")

	stored := string(f.records.records["session-1"])
	require.NotContains(t, stored, sharedID)
	require.NotContains(t, stored, "shared-value")
	require.NotContains(t, stored, "ws-1")
	require.NotContains(t, stored, "slot-shared")

	// Recreate the manager over the same durable row and rotate the delivered
	// target; a different eligible viewer can compare using one authorized
	// revision metadata read.
	f.recreateManager()
	f.rotateShared(sharedID, "shared-v2")
	f.store.resetReadCounts()
	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{Key: "SLOT_SHARED", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue}}, changes)
	require.Equal(t, [3]int{1, 0, 0}, f.store.readCounts())

	// Revoking either authority independently yields unknown without reading
	// revision metadata.
	f.roles["viewer"] = authz.WorkspaceRoleViewer
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.roles["viewer"] = authz.WorkspaceRoleCollaborator

	f.active["launcher"] = false
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.active["launcher"] = true

	// Mutable session attribution is never launch authority: an eligible
	// replacement actor in session state cannot substitute for the recorded
	// launcher, and changing session attribution does not invalidate the
	// original principal while that principal remains authorized.
	originalLauncher := f.session.ExecutorActorUserID
	f.session.ExecutorActorUserID = "stranger"
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.NotEmpty(t, changes)
	require.Equal(t, [3]int{1, 0, 0}, f.store.readCounts())
	f.session.ExecutorActorUserID = "viewer"
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.NotEmpty(t, changes)
	require.Equal(t, [3]int{1, 0, 0}, f.store.readCounts())
	f.session.ExecutorActorUserID = ""
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.NotEmpty(t, changes)
	require.Equal(t, [3]int{1, 0, 0}, f.store.readCounts())
	f.session.ExecutorActorUserID = "viewer"
	f.active["launcher"] = false
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.active["launcher"] = true
	f.session.ExecutorActorUserID = originalLauncher

	// A legacy version 4 record without immutable launch authority cannot
	// prove the original principal and stays unknown before revision access.
	var storedRecord runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(f.records.records["session-1"], &storedRecord))
	require.Equal(t, "launcher", storedRecord.LaunchUserID)
	storedRecord.LaunchUserID = ""
	missingAuthority, err := json.Marshal(storedRecord)
	require.NoError(t, err)
	originalRecord := f.records.records["session-1"]
	f.records.records["session-1"] = missingAuthority
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.records.records["session-1"] = originalRecord

	// Unbound, missing and deleted targets remain unknown without a revision
	// read; the declaration stays present so it cannot become a removed key.
	originalBinding := f.bindings["ws-1|slot-shared"]
	f.setBinding("ws-1", "slot-shared", "")
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.setBinding("ws-1", "slot-shared", "missing-target")
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.setBinding("ws-1", "slot-shared", originalBinding)

	// Removing the definition yields a removed key, not an unknown state.
	originalVars := append([]models.ProfileEnvVar(nil), f.profile.EnvVars...)
	filtered := make([]models.ProfileEnvVar, 0, len(originalVars))
	for _, entry := range originalVars {
		if entry.Key != "SLOT_SHARED" {
			filtered = append(filtered, entry)
		}
	}
	f.profile.EnvVars = filtered
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{Key: "SLOT_SHARED", Change: runtimeenv.KeyRemoved}}, changes)
	f.profile.EnvVars = originalVars

	// Missing revision metadata yields unknown.
	f.runtime.emptyRevision = true
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	f.runtime.emptyRevision = false

	// A legacy version 3 record remains unverified until fresh provisioning.
	legacy := []byte(`{"version":3,"execution_id":"execution-1","environment_id":"environment-1","salt":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","keys":{},"definitions":{}}`)
	f.records.records["session-1"] = legacy
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())

	// A superseded execution record is unknown without revision access.
	f.launch("execution-2")
	f.manager.runningWriter.(*launchFreshnessRunningReader).running.AgentExecutionID = "execution-3"
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.launch("execution-4")

	// Automation run authority is bound at launch, requires the exact recorded
	// run/task/creator and a current grant before revision metadata is read,
	// and is unaffected by later task metadata or session attribution changes.
	f.launchWithMetadata("execution-4", map[string]interface{}{models.MetaKeyAutomationRunID: "run-1"})
	var storedAutomation runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(f.records.records["session-1"], &storedAutomation))
	require.Equal(t, "run-1", storedAutomation.AutomationRunID)
	require.Equal(t, "launcher", storedAutomation.LaunchUserID)
	delete(f.task.Metadata, models.MetaKeyAutomationRunID)
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	grantValid := true
	var verifiedTask, verifiedRun, verifiedUser string
	verifyCalls := 0
	f.manager.SetExecutionPrincipalRunVerifier(func(_ context.Context, taskID, runID, userID string) error {
		verifyCalls++
		verifiedTask, verifiedRun, verifiedUser = taskID, runID, userID
		if !grantValid {
			return errors.New("automation grant or creator unavailable")
		}
		return nil
	})
	f.store.resetReadCounts()
	require.NoError(t, f.pendingExpectRecorded(f.contextFor("viewer")))
	require.Equal(t, "task-1", verifiedTask)
	require.Equal(t, "run-1", verifiedRun)
	require.Equal(t, "launcher", verifiedUser)
	require.Equal(t, [3]int{1, 0, 0}, f.store.readCounts())
	require.Positive(t, verifyCalls)
	// Replacing session attribution with an eligible viewer cannot bypass the
	// recorded automation principal or its revoked authority.
	f.session.ExecutorActorUserID = "viewer"
	grantValid = false
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.session.ExecutorActorUserID = "launcher"
	grantValid = true

	// A proven retained-process warm resume preserves the recorded authority
	// and difference for the newly registered execution while resolution still
	// computes the current target; only a fresh provisioning replaces the
	// baseline. Attribution changes after warm resume still use the original
	// launch principal.
	f.rotateShared(sharedID, "shared-v3")
	var baseline runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(f.records.records["session-1"], &baseline))
	resumedEnv := f.launchWarmResume("execution-5")
	require.Equal(t, "shared-v3", resumedEnv["SLOT_SHARED"])
	var resumed runtimeenv.LaunchRecord
	require.NoError(t, json.Unmarshal(f.records.records["session-1"], &resumed))
	require.Equal(t, "execution-5", resumed.ExecutionID)
	carried := baseline
	carried.ExecutionID = "execution-5"
	require.Equal(t, carried, resumed)
	f.session.ExecutorActorUserID = "viewer"
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.NotEmpty(t, changes)
	require.Equal(t, [3]int{1, 0, 0}, f.store.readCounts())
	f.active["launcher"] = false
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.active["launcher"] = true
	f.session.ExecutorActorUserID = "launcher"

	// Task metadata added after a fresh launch without an automation run does
	// not invent launch authority; the recorded principal remains the launcher.
	f.launch("execution-6")
	f.task.Metadata[models.MetaKeyAutomationRunID] = "run-added-later"
	verifyCalls = 0
	f.store.resetReadCounts()
	require.NoError(t, f.pendingExpectRecorded(f.contextFor("viewer")))
	require.Zero(t, verifyCalls)
	require.Equal(t, [3]int{1, 0, 0}, f.store.readCounts())
	delete(f.task.Metadata, models.MetaKeyAutomationRunID)
}

func TestTaskEnvironmentPendingAdmissionIsReadOnly(t *testing.T) {
	f := newSlotTestFixture(t)
	sharedID := f.createShared("slot-readonly", "shared-value")
	f.bindSlot(f.profile, "SLOT_READONLY", "slot-readonly", "ws-1", sharedID)
	f.launch("execution-1")
	readOnly := false
	f.manager.SetExecutorAdmission(func(ctx context.Context, sessionID, executorID, profileID string) (context.Context, error) {
		readOnly = models.ReadOnlyExecutorAdmissionFromContext(ctx)
		return ctx, nil
	})
	require.NoError(t, f.pendingExpectRecorded(f.contextFor("viewer")))
	require.True(t, readOnly, "pending comparison admission must not mutate session attribution")
}

func TestTaskEnvironmentPendingOrgSlotTrust(t *testing.T) {
	f := newSlotTestFixture(t)
	orgID := f.createOrg("slot-org", "org-value")
	f.bindSlot(f.profile, "SLOT_ORG", "slot-org", "ws-1", orgID)
	f.launch("execution-1")
	f.rotateOrg(orgID, "org-v2")
	f.store.resetReadCounts()
	changes, recorded, err := f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{Key: "SLOT_ORG", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue}}, changes)
	require.Equal(t, [3]int{0, 2, 0}, f.store.readCounts())

	f.identitiesLockSetOrgID(t, "launcher", "foreign")
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.identitiesLockSetOrgID(t, "launcher", "tenant")

	f.identitiesLockSetOrgID(t, "viewer", "foreign")
	f.store.resetReadCounts()
	changes, recorded, err = f.pending(f.contextFor("viewer"))
	require.NoError(t, err)
	require.Empty(t, changes)
	require.False(t, recorded)
	require.Equal(t, [3]int{0, 0, 0}, f.store.readCounts())
	f.identitiesLockSetOrgID(t, "viewer", "tenant")
}

func (f *slotTestFixture) pendingExpectRecorded(ctx context.Context) error {
	changes, recorded, err := f.pending(ctx)
	if err != nil {
		return err
	}
	if !recorded || len(changes) != 0 {
		return errors.New("pending comparison was not verified current")
	}
	return nil
}

func (f *slotTestFixture) resumedExecution(executionID string, retainedProcess bool) *AgentExecution {
	return resumedExecutionForTest(f.task.WorkspaceID, executionID, "environment-1", retainedProcess)
}

func (f *slotTestFixture) launchWarmResume(executionID string) map[string]string {
	f.t.Helper()
	previousExecutionID := f.records.currentExecutionIDs["session-1"]
	f.setCurrentExecution(executionID)
	definitions := executorProfileEnvironmentDefinitionsFromProfile(f.profile)
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
		WorkspaceID: f.task.WorkspaceID, PreviousExecutionID: previousExecutionID,
		EnvironmentDefinitions: definitions,
	}
	ctx := f.contextFor("launcher")
	env, err := f.manager.resolveStrictEnvironment(ctx, executionID, req, &testAgent{id: "test-agent", enabled: true}, f.agent)
	require.NoError(f.t, err)
	require.Nil(f.t, req.launchEnvironmentRecord)
	execution := f.resumedExecution(executionID, true)
	f.manager.persistLaunchEnvironmentRecord(ctx, execution, req.launchEnvironmentRecord)
	f.manager.persistResumedLaunchEnvironmentRecord(ctx, execution, previousExecutionID)
	return env
}

func (f *slotTestFixture) identitiesLockSetOrgID(t *testing.T, userID, orgID string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	identity := f.idents[userID]
	identity.OrgID = orgID
	f.idents[userID] = identity
}
