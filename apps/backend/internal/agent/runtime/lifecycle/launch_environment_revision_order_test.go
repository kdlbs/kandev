package lifecycle

import (
	"context"
	"testing"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/secrets"
)

// racingSecretStore delivers the value of revision r1, then records a
// concurrent update to r2 before anything else reads the secret.
type racingSecretStore struct {
	secrets.SecretStore
	revision string
}

func (s *racingSecretStore) Get(_ context.Context, id string) (*secrets.Secret, error) {
	return &secrets.Secret{ID: id, Scope: secrets.ScopeGlobal}, nil
}

func (s *racingSecretStore) Reveal(context.Context, string) (string, error) {
	s.revision = "r2"
	return "value-of-r1", nil
}

func (s *racingSecretStore) ValueRevisions(_ context.Context, ids []string) (map[string]string, error) {
	result := make(map[string]string, len(ids))
	for _, id := range ids {
		result[id] = s.revision
	}
	return result, nil
}

// A secret updated while a launch resolves its values must still read as
// reset-needed: the record keeps the revision read before delivery.
func TestLaunchRecordReadsSecretRevisionsBeforeResolvingValues(t *testing.T) {
	store := &racingSecretStore{revision: "r1"}
	m := newTestManager(t)
	m.secretStore = store
	m.launchEnvironmentStore = &memoryLaunchEnvironmentStore{records: map[string][]byte{}}
	definition := runtimeenv.Definition{Key: "NPM_TOKEN", SecretID: "s1", Origin: runtimeenv.OriginRepositoryPrefix + "repo-1"}
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
		EnvironmentDefinitions: []runtimeenv.Definition{definition},
	}

	env, err := m.resolveStrictEnvironment(context.Background(), "execution-1", req, &testAgent{id: "test-agent", enabled: true}, nil)
	if err != nil {
		t.Fatalf("resolveStrictEnvironment(): %v", err)
	}
	if env["NPM_TOKEN"] != "value-of-r1" || req.launchEnvironmentRecord == nil {
		t.Fatalf("env=%v record=%v", env["NPM_TOKEN"], req.launchEnvironmentRecord)
	}

	current := func(runtimeenv.Definition) string { return store.revision }
	changes := runtimeenv.DiffLaunchRecord(*req.launchEnvironmentRecord, []runtimeenv.Definition{definition}, current)
	if len(changes) != 1 || changes[0].Cause != runtimeenv.CauseSecretValue {
		t.Fatalf("changes = %+v, want NPM_TOKEN changed by its secret value", changes)
	}
}
