package lifecycle

import (
	"context"
	"testing"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
)

func newConflictReader() *recoveryEnvironmentReader {
	return &recoveryEnvironmentReader{
		fakeExecutorProfileReader: fakeExecutorProfileReader{profiles: map[string]*models.ExecutorProfile{
			"exec-1": {ID: "exec-1", EnvVars: []models.ProfileEnvVar{{Key: "DB_URL", Value: "postgres://"}}},
		}},
		taskRepositories: []*models.TaskRepository{{RepositoryID: "repo-api"}, {RepositoryID: "repo-web"}},
		repositories: map[string]*models.Repository{
			"repo-api": {ID: "repo-api", Name: "api", WorkspaceID: "ws-1", SecretBindings: []models.RepositorySecretBinding{
				{Key: "NPM_TOKEN", SecretID: "s1"}, {Key: "DB_URL", SecretID: "s2"},
			}},
			"repo-web": {ID: "repo-web", Name: "web", WorkspaceID: "ws-1", SecretBindings: []models.RepositorySecretBinding{
				{Key: "NPM_TOKEN", SecretID: "s1"},
			}},
		},
	}
}

func TestTaskEnvironmentConflictsUsesExecutorProfileAndRepositories(t *testing.T) {
	m := &Manager{executorProfileReader: newConflictReader()}
	conflicts, err := m.TaskEnvironmentConflicts(context.Background(), TaskEnvironmentConflictRequest{
		TaskID: "task-1", WorkspaceID: "ws-1", ExecutorProfileID: "exec-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 || conflicts[0].Key != "DB_URL" || len(conflicts[0].Origins) != 2 {
		t.Fatalf("conflicts = %+v, want DB_URL from executor profile and api", conflicts)
	}
}

func TestTaskEnvironmentConflictsAppliesDraftToOneRepository(t *testing.T) {
	reader := newConflictReader()
	m := &Manager{executorProfileReader: reader}
	draft := &RepositoryBindingDraft{RepositoryID: "repo-web", Bindings: []models.RepositorySecretBinding{{Key: "NPM_TOKEN", SecretID: "s9"}}}
	conflicts, err := m.TaskEnvironmentConflicts(context.Background(), TaskEnvironmentConflictRequest{
		TaskID: "task-1", WorkspaceID: "ws-1", Draft: draft,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 || conflicts[0].Key != "NPM_TOKEN" {
		t.Fatalf("conflicts = %+v, want NPM_TOKEN", conflicts)
	}
	want := map[string]bool{runtimeenv.RepositoryOrigin("api"): true, runtimeenv.RepositoryOrigin("web"): true}
	for _, origin := range conflicts[0].Origins {
		if !want[origin] {
			t.Fatalf("unexpected origin %q", origin)
		}
	}
	if got := reader.repositories["repo-web"].SecretBindings[0].SecretID; got != "s1" {
		t.Fatalf("draft mutated stored bindings: %s", got)
	}
}

func TestTaskEnvironmentConflictsRejectsDraftForUnattachedRepository(t *testing.T) {
	m := &Manager{executorProfileReader: newConflictReader()}
	draft := &RepositoryBindingDraft{RepositoryID: "repo-other"}
	if _, err := m.TaskEnvironmentConflicts(context.Background(), TaskEnvironmentConflictRequest{
		TaskID: "task-1", WorkspaceID: "ws-1", Draft: draft,
	}); err == nil {
		t.Fatal("expected error for a draft repository that is not attached")
	}
}

func TestTaskEnvironmentConflictsIncludesAgentProfileLikeLaunch(t *testing.T) {
	m := &Manager{
		executorProfileReader: newConflictReader(),
		profileResolver: automationCredentialProfileResolver{info: &AgentProfileInfo{
			EnvVars: []settingsmodels.ProfileEnvVar{{Key: "NPM_TOKEN", Value: "agent-literal"}},
		}},
	}
	conflicts, err := m.TaskEnvironmentConflicts(context.Background(), TaskEnvironmentConflictRequest{
		TaskID: "task-1", WorkspaceID: "ws-1", AgentProfileID: "agent-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 || conflicts[0].Key != "NPM_TOKEN" {
		t.Fatalf("conflicts = %+v, want NPM_TOKEN from the secret veto", conflicts)
	}
	found := false
	for _, origin := range conflicts[0].Origins {
		found = found || origin == runtimeenv.OriginAgentProfile
	}
	if !found {
		t.Fatalf("origins %v do not name the agent profile", conflicts[0].Origins)
	}
}
