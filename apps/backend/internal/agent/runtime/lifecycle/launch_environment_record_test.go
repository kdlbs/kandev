package lifecycle

import (
	"context"
	"testing"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
)

type memoryLaunchEnvironmentStore struct{ records map[string][]byte }

func (s *memoryLaunchEnvironmentStore) PutSessionLaunchEnvironment(_ context.Context, sessionID string, record []byte) error {
	s.records[sessionID] = record
	return nil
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
		executorProfileReader:  reader,
		secretStore:            store,
		launchEnvironmentStore: &memoryLaunchEnvironmentStore{records: map[string][]byte{}},
	}
	req := TaskEnvironmentConflictRequest{TaskID: "task-1", WorkspaceID: "ws-1", ExecutorProfileID: "exec-1"}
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
	launch := &LaunchRequest{SessionID: "session-1", EnvironmentDefinitions: definitions}
	m.persistLaunchEnvironmentRecord(ctx, launch.SessionID, m.newLaunchEnvironmentRecord(ctx, launch, nil, nil))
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
	if err := m.launchEnvironmentStore.PutSessionLaunchEnvironment(context.Background(), "session-1", []byte(`{"version":1,"salt":"AA==","keys":{"API_URL":"00"}}`)); err != nil {
		t.Fatal(err)
	}
	if _, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req); err != nil || recorded {
		t.Fatalf("version 1 record: recorded=%v err=%v, want absent", recorded, err)
	}
}

func TestTaskEnvironmentPendingWithoutRecord(t *testing.T) {
	m, _, _, req := launchRecordManager(t)
	changes, recorded, err := m.TaskEnvironmentPending(context.Background(), "session-1", req)
	if err != nil || recorded || len(changes) != 0 {
		t.Fatalf("no record: changes=%v recorded=%v err=%v", changes, recorded, err)
	}
}
