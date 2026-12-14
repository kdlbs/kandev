package backendapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

type secretReferenceFixture struct {
	agents         []*settingsmodels.Agent
	profiles       []*settingsmodels.AgentProfile
	executors      []*models.ExecutorProfile
	workspaces     []*models.Workspace
	repositories   map[string][]*models.Repository
	automations    map[string][]*automation.Automation
	automationByID map[string]*automation.Automation
	fail           string
}

var errReferenceRead = errors.New("reference storage unavailable")

func (f *secretReferenceFixture) ListExecutors(context.Context) ([]*models.Executor, error) {
	parents := make([]*models.Executor, 0, len(f.executors))
	for _, profile := range f.executors {
		parents = append(parents, &models.Executor{ID: profile.ExecutorID})
	}
	return parents, nil
}

func (f *secretReferenceFixture) ListAgents(context.Context) ([]*settingsmodels.Agent, error) {
	if f.fail == "agents" {
		return nil, errReferenceRead
	}
	return f.agents, nil
}
func (f *secretReferenceFixture) ListAgentProfiles(context.Context, string) ([]*settingsmodels.AgentProfile, error) {
	if f.fail == "profiles" {
		return nil, errReferenceRead
	}
	return f.profiles, nil
}
func (f *secretReferenceFixture) ListAllExecutorProfiles(context.Context) ([]*models.ExecutorProfile, error) {
	if f.fail == "executors" {
		return nil, errReferenceRead
	}
	return f.executors, nil
}
func (f *secretReferenceFixture) ListWorkspaces(context.Context) ([]*models.Workspace, error) {
	if f.fail == "workspaces" {
		return nil, errReferenceRead
	}
	return f.workspaces, nil
}
func (f *secretReferenceFixture) ListRepositories(_ context.Context, workspaceID string) ([]*models.Repository, error) {
	if f.fail == "repositories" {
		return nil, errReferenceRead
	}
	return f.repositories[workspaceID], nil
}
func (f *secretReferenceFixture) ListAutomations(_ context.Context, workspaceID string) ([]*automation.Automation, error) {
	if f.fail == "automations" {
		return nil, errReferenceRead
	}
	return f.automations[workspaceID], nil
}
func (f *secretReferenceFixture) GetAutomation(_ context.Context, id string) (*automation.Automation, error) {
	if f.fail == "automation_details" {
		return nil, errReferenceRead
	}
	return f.automationByID[id], nil
}

func newSecretReferenceFixture() *secretReferenceFixture {
	return &secretReferenceFixture{
		agents: []*settingsmodels.Agent{{ID: "claude"}},
		profiles: []*settingsmodels.AgentProfile{
			{ID: "profile", Name: "Claude", EnvVars: []settingsmodels.ProfileEnvVar{
				{Key: "MY_TOKEN", SecretID: "secret"}, {Key: "LITERAL", Value: "secret"}, {Key: "OTHER", SecretID: "other"},
			}},
			{ID: "visible-profile", Name: "Visible", WorkspaceID: "visible", EnvVars: []settingsmodels.ProfileEnvVar{
				{Key: "VISIBLE_TOKEN", SecretID: "secret"},
			}},
			{ID: "private-profile", Name: "Private", WorkspaceID: "private", EnvVars: []settingsmodels.ProfileEnvVar{
				{Key: "PRIVATE_TOKEN", SecretID: "secret"},
			}},
		},
		executors:  []*models.ExecutorProfile{{ID: "executor", Name: "Local", EnvVars: []models.ProfileEnvVar{{Key: "EXEC_TOKEN", SecretID: "secret"}}}},
		workspaces: []*models.Workspace{{ID: "visible"}, {ID: "private"}},
		automations: map[string][]*automation.Automation{
			"visible": {{ID: "automation-visible", WorkspaceID: "visible", Name: "Daily review"}},
			"private": {{ID: "automation-private", WorkspaceID: "private", Name: "Private review"}},
		},
		automationByID: map[string]*automation.Automation{
			"automation-visible": {
				ID: "automation-visible", WorkspaceID: "visible", Name: "Daily review",
				CredentialChoices: []automation.CredentialChoiceProjection{{
					Kind: automation.CredentialChoicePersonal, Key: "AUTO_TOKEN", SecretID: "secret",
				}},
			},
			"automation-private": {
				ID: "automation-private", WorkspaceID: "private", Name: "Private review",
				CredentialChoices: []automation.CredentialChoiceProjection{{
					Kind: automation.CredentialChoicePersonal, Key: "PRIVATE_AUTO_TOKEN", SecretID: "secret",
				}},
			},
		},
		repositories: map[string][]*models.Repository{
			"visible": {{ID: "repo", Name: "App", WorkspaceID: "visible", SecretBindings: []models.RepositorySecretBinding{{Key: "REPO_TOKEN", SecretID: "secret"}}}},
			"private": {{ID: "private-id", Name: "Private app", WorkspaceID: "private", SecretBindings: []models.RepositorySecretBinding{{Key: "PRIVATE_KEY", SecretID: "secret"}}}},
		},
	}
}

// @covers AC-WORKSPACES-REPOSITORY-SECRETS-001.9
func TestSecretReferenceDiscoveryAndRedaction(t *testing.T) {
	f := newSecretReferenceFixture()
	checker := secretReferenceChecker{agents: f, tasks: f, automations: f, authorizeWorkspace: func(_ context.Context, id string) error {
		if id == "private" {
			return repoerrors.ErrWorkspaceNotFound
		}
		return nil
	}}
	refs, err := checker.list(context.Background(), "secret")
	if err != nil {
		t.Fatal(err)
	}
	want := []secrets.Reference{
		{Kind: "agent_profile", ID: "profile", Name: "Claude", Key: "MY_TOKEN"},
		{Kind: "agent_profile", ID: "visible-profile", Name: "Visible", Key: "VISIBLE_TOKEN"},
		{Kind: "agent_profile"},
		{Kind: "executor_profile", ID: "executor", Name: "Local", Key: "EXEC_TOKEN"},
		{Kind: "repository", ID: "repo", Name: "App", Key: "REPO_TOKEN"},
		{Kind: "repository"},
		{Kind: "automation", ID: "automation-visible", Name: "Daily review", Key: "AUTO_TOKEN"},
		{Kind: "automation"},
	}
	if !reflect.DeepEqual(refs, want) {
		t.Fatalf("references = %#v, want %#v", refs, want)
	}
	refs, err = checker.list(context.Background(), "absent")
	if err != nil || len(refs) != 0 {
		t.Fatalf("unreferenced = %v, %v", refs, err)
	}
}

// @covers AC-WORKSPACES-REPOSITORY-SECRETS-001.11
func TestSecretReferenceReadFailure(t *testing.T) {
	for _, stage := range []string{"agents", "profiles", "executors", "workspaces", "repositories", "automations", "automation_details", "authorization"} {
		t.Run(stage, func(t *testing.T) {
			f := newSecretReferenceFixture()
			f.fail = stage
			checker := secretReferenceChecker{agents: f, tasks: f, automations: f, authorizeWorkspace: func(context.Context, string) error {
				if stage == "authorization" {
					return errReferenceRead
				}
				return nil
			}}
			refs, err := checker.list(context.Background(), "secret")
			if !errors.Is(err, errReferenceRead) || refs != nil {
				t.Fatalf("references = %v, error = %v", refs, err)
			}
		})
	}
}

func TestSecretReferenceDiscoveryRequiresAutomationReader(t *testing.T) {
	f := newSecretReferenceFixture()
	checker := secretReferenceChecker{agents: f, tasks: f, authorizeWorkspace: func(context.Context, string) error {
		return nil
	}}

	refs, err := checker.list(context.Background(), "secret")

	if refs != nil || err == nil {
		t.Fatalf("references = %v, error = %v; want fail-closed automation reference lookup", refs, err)
	}
}
