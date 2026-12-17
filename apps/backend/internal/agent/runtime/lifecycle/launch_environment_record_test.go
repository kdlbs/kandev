package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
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
