package lifecycle

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/remoteauth"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/executors/authmode"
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

func newConflictManager(reader *recoveryEnvironmentReader, agentName string, profile *AgentProfileInfo) *Manager {
	registry := newTestRegistry()
	if agentName == "codex-acp" {
		if err := registry.Replace(&qualifiedCodexAgent{CodexACP: agents.NewCodexACP()}); err != nil {
			panic(err)
		}
	}
	if profile == nil {
		profile = &AgentProfileInfo{}
	}
	profile.AgentName = agentName
	return &Manager{
		executorProfileReader: reader,
		profileResolver:       automationCredentialProfileResolver{info: profile},
		registry:              registry,
	}
}

func conflictRequest() TaskEnvironmentConflictRequest {
	return TaskEnvironmentConflictRequest{
		SessionID: "session-1", ExecutorID: "executor-1", TaskID: "task-1", WorkspaceID: "ws-1",
		ExecutorProfileID: "exec-1", AgentProfileID: "agent-1", ExecutorType: string(models.ExecutorTypeLocal),
	}
}

func TestTaskEnvironmentConflictsUsesExecutorProfileAndRepositories(t *testing.T) {
	m := newConflictManager(newConflictReader(), "claude-acp", nil)
	conflicts, err := m.TaskEnvironmentConflicts(context.Background(), conflictRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts.Conflicts) != 1 || conflicts.Conflicts[0].Key != "DB_URL" || len(conflicts.Conflicts[0].Origins) != 2 {
		t.Fatalf("conflicts = %+v, want DB_URL from executor profile and api", conflicts.Conflicts)
	}
}

func TestTaskEnvironmentConflictsAppliesDraftToOneRepository(t *testing.T) {
	reader := newConflictReader()
	reader.profiles["exec-1"].EnvVars = nil
	m := newConflictManager(reader, "claude-acp", nil)
	draft := &RepositoryBindingDraft{RepositoryID: "repo-web", Bindings: []models.RepositorySecretBinding{{Key: "NPM_TOKEN", SecretID: "s9"}}}
	req := conflictRequest()
	req.Draft = draft
	conflicts, err := m.TaskEnvironmentConflicts(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts.Conflicts) != 1 || conflicts.Conflicts[0].Key != "NPM_TOKEN" {
		t.Fatalf("conflicts = %+v, want NPM_TOKEN", conflicts.Conflicts)
	}
	want := map[string]bool{runtimeenv.RepositoryOrigin("api"): true, runtimeenv.RepositoryOrigin("web"): true}
	for _, origin := range conflicts.Conflicts[0].Origins {
		if !want[origin] {
			t.Fatalf("unexpected origin %q", origin)
		}
	}
	if got := reader.repositories["repo-web"].SecretBindings[0].SecretID; got != "s1" {
		t.Fatalf("draft mutated stored bindings: %s", got)
	}
}

func TestTaskEnvironmentConflictsRejectsDraftForUnattachedRepository(t *testing.T) {
	m := newConflictManager(newConflictReader(), "claude-acp", nil)
	draft := &RepositoryBindingDraft{RepositoryID: "repo-other"}
	req := conflictRequest()
	req.Draft = draft
	if _, err := m.TaskEnvironmentConflicts(context.Background(), req); err == nil {
		t.Fatal("expected error for a draft repository that is not attached")
	}
}

func TestTaskEnvironmentConflictsRunsExecutorAdmission(t *testing.T) {
	manager := newConflictManager(newConflictReader(), "claude-acp", nil)
	denied := errors.New("executor profile access denied")
	var gotSessionID, gotExecutorID, gotProfileID string
	var readOnly bool
	manager.SetExecutorAdmission(func(ctx context.Context, sessionID, executorID, profileID string) (context.Context, error) {
		gotSessionID, gotExecutorID, gotProfileID = sessionID, executorID, profileID
		readOnly = models.ReadOnlyExecutorAdmissionFromContext(ctx)
		return ctx, denied
	})
	_, err := manager.TaskEnvironmentConflicts(context.Background(), conflictRequest())
	if !errors.Is(err, denied) {
		t.Fatalf("conflict check error = %v, want admission denial", err)
	}
	if gotSessionID != "session-1" || gotExecutorID != "executor-1" || gotProfileID != "exec-1" {
		t.Fatalf("admission inputs = %q/%q/%q", gotSessionID, gotExecutorID, gotProfileID)
	}
	if !readOnly {
		t.Fatal("conflict preview admission must be read-only")
	}
}

func TestTaskEnvironmentConflictsIncludesAgentProfileLikeLaunch(t *testing.T) {
	reader := newConflictReader()
	reader.profiles["exec-1"].EnvVars = nil
	m := newConflictManager(reader, "claude-acp", &AgentProfileInfo{
		EnvVars: []settingsmodels.ProfileEnvVar{{Key: "NPM_TOKEN", Value: "agent-literal"}},
	})
	conflicts, err := m.TaskEnvironmentConflicts(context.Background(), conflictRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts.Conflicts) != 1 || conflicts.Conflicts[0].Key != "NPM_TOKEN" {
		t.Fatalf("conflicts = %+v, want NPM_TOKEN from the secret veto", conflicts.Conflicts)
	}
	found := false
	for _, origin := range conflicts.Conflicts[0].Origins {
		found = found || origin == runtimeenv.OriginAgentProfile
	}
	if !found {
		t.Fatalf("origins %v do not name the agent profile", conflicts.Conflicts[0].Origins)
	}
}

func TestTaskEnvironmentConflictPolicyParity(t *testing.T) {
	const providerKey = "OPENAI_API_KEY"
	tests := []struct {
		name         string
		executorType models.ExecutorType
		config       map[string]string
		wantConflict bool
		wantExcluded []runtimeenv.SourceDisposition
	}{
		{
			name:         "managed remote",
			executorType: models.ExecutorTypeSSH,
			config:       map[string]string{authmode.ConfigKey: string(authmode.Managed)},
			wantConflict: true,
			wantExcluded: []runtimeenv.SourceDisposition{{Key: providerKey, Origin: runtimeenv.OriginExecutorProfile, Disposition: runtimeenv.DispositionExcluded}},
		},
		{
			name:         "executor owned",
			executorType: models.ExecutorTypeSSH,
			config:       map[string]string{authmode.ConfigKey: string(authmode.Executor)},
			wantConflict: false,
			wantExcluded: []runtimeenv.SourceDisposition{
				{Key: providerKey, Origin: runtimeenv.OriginExecutorProfile, Disposition: runtimeenv.DispositionExcluded},
				{Key: providerKey, Origin: runtimeenv.OriginAgentProfile, Disposition: runtimeenv.DispositionExcluded},
			},
		},
		{
			name:         "proxy",
			executorType: models.ExecutorTypeSSH,
			config: map[string]string{
				authmode.ConfigKey:                   string(authmode.Managed),
				remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"proxy-secret"}]}}`,
			},
			wantConflict: false,
			wantExcluded: []runtimeenv.SourceDisposition{
				{Key: providerKey, Origin: runtimeenv.OriginExecutorProfile, Disposition: runtimeenv.DispositionExcluded},
				{Key: providerKey, Origin: runtimeenv.OriginAgentProfile, Disposition: runtimeenv.DispositionExcluded},
				{Key: providerKey, Origin: runtimeenv.RepositoryOrigin("api"), Disposition: runtimeenv.DispositionExcluded},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			reader := newConflictReader()
			reader.taskRepositories = []*models.TaskRepository{{RepositoryID: "repo-api"}}
			reader.profiles["exec-1"].Config = tc.config
			executorDefinition := models.ProfileEnvVar{Key: providerKey, Value: "executor-value"}
			agentDefinition := models.ProfileEnvVar{Key: providerKey, Value: "agent-value"}
			if tc.name != "managed remote" {
				executorDefinition = models.ProfileEnvVar{Key: providerKey, SecretID: "executor-secret"}
				agentDefinition = models.ProfileEnvVar{Key: providerKey, SecretID: "agent-secret"}
			}
			reader.profiles["exec-1"].EnvVars = []models.ProfileEnvVar{executorDefinition}
			reader.repositories["repo-api"].SecretBindings = []models.RepositorySecretBinding{{Key: providerKey, SecretID: "repo-secret"}}
			profile := &AgentProfileInfo{EnvVars: []models.ProfileEnvVar{agentDefinition}}
			agentName := "codex-acp"
			manager := newConflictManager(reader, agentName, profile)
			req := conflictRequest()
			req.ExecutorType = string(tc.executorType)

			result, err := manager.TaskEnvironmentConflicts(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(result.Conflicts) > 0; got != tc.wantConflict {
				t.Fatalf("conflicts = %+v, want conflict=%t", result.Conflicts, tc.wantConflict)
			}
			for _, want := range tc.wantExcluded {
				if !containsDisposition(result.Sources, want) {
					t.Fatalf("sources = %+v, missing excluded source %+v", result.Sources, want)
				}
			}
			for _, conflict := range result.Conflicts {
				for _, origin := range conflict.Origins {
					if origin == runtimeenv.OriginExecutorProfile && tc.name != "managed remote" {
						t.Fatalf("excluded provider origin %q appeared in conflicts %+v", origin, result.Conflicts)
					}
				}
			}

			launchReq := &LaunchRequest{
				AgentAuthMode:           authmode.Managed,
				ExecutorType:            string(tc.executorType),
				ExecutorProfileConfig:   tc.config,
				ExecutorProfileResolved: true,
			}
			if tc.name == "executor owned" {
				launchReq.AgentAuthMode = authmode.Executor
			}
			if tc.name == "proxy" {
				launchReq.LLMProxy = &llmproxy.Intent{Adapter: llmproxy.AdapterCodexACP}
			}
			definitions := []runtimeenv.Definition{
				{Key: providerKey, Literal: executorDefinition.Value, SecretID: executorDefinition.SecretID, Origin: runtimeenv.OriginExecutorProfile},
				{Key: providerKey, Literal: agentDefinition.Value, SecretID: agentDefinition.SecretID, Origin: runtimeenv.OriginAgentProfile},
				{Key: providerKey, SecretID: "repo-secret", Origin: runtimeenv.RepositoryOrigin("api")},
			}
			shared := runtimeenv.SelectSources(definitions, launchProviderPolicy(launchReq, &qualifiedCodexAgent{CodexACP: agents.NewCodexACP()}))
			if !reflect.DeepEqual(shared.Sources, result.Sources) {
				t.Fatalf("launch source decisions = %+v, preview = %+v", shared.Sources, result.Sources)
			}
		})
	}
}

func containsDisposition(sources []runtimeenv.SourceDisposition, want runtimeenv.SourceDisposition) bool {
	for _, source := range sources {
		if source == want {
			return true
		}
	}
	return false
}
