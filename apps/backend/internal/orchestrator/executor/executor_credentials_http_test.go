package executor

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/gitcredentials"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func httpPluginRepositoryInfo() *repoInfo {
	return &repoInfo{
		RepositoryID: "repo-1",
		Repository: &models.Repository{
			Provider: "forgejo", ProviderHost: "http://forge.internal:3000",
			ProviderOwner: "team", ProviderName: "widgets",
			RemoteURL: "http://forge.internal:3000/team/widgets.git",
		},
	}
}

func TestConfigurePluginGitCredentialsEmitsHTTPSchemeHelper(t *testing.T) {
	executor := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	issuer := &fakeGitHubCredentialLeaseIssuer{lease: gitcredentials.Lease{Token: "opaque-lease"}}
	executor.SetGitHubCredentialBroker(issuer, "https://kandev.example/api/github/credentials/resolve")
	executor.SetPluginInsecureHTTPPolicy(func(provider string) bool { return provider == "forgejo" })
	req := &LaunchAgentRequest{
		TaskID: "task-1", WorkspaceID: "workspace-1", SessionID: "session-1",
		ExecutorType: string(models.ExecutorTypeWorktree), Env: map[string]string{},
	}

	if err := executor.configureGitCredentialBrokerForRepositories(context.Background(), req, []*repoInfo{httpPluginRepositoryInfo()}); err != nil {
		t.Fatalf("configureGitCredentialBrokerForRepositories() error = %v", err)
	}
	if len(issuer.requests) != 1 || issuer.requests[0].Scheme != "http" {
		t.Fatalf("issued scopes = %+v, want one http scope", issuer.requests)
	}
	if got := req.Env["KANDEV_GITHUB_CREDENTIAL_PROTOCOL"]; got != "http" {
		t.Fatalf("credential protocol env = %q, want http", got)
	}
	config := indexedGitConfig(req.Env)
	if config["credential.http://forge.internal:3000.helper"] != gitCredentialHelper {
		t.Fatalf("helper config = %v, want credential.http://forge.internal:3000.helper", config)
	}
	var scopes []githubCredentialScope
	if err := json.Unmarshal([]byte(req.Env["KANDEV_GITHUB_CREDENTIAL_SCOPES"]), &scopes); err != nil {
		t.Fatalf("decode scopes: %v", err)
	}
	if len(scopes) != 1 || scopes[0].Protocol != "http" {
		t.Fatalf("serialized scopes = %+v, want protocol http", scopes)
	}
}

func TestConfigurePluginGitCredentialsFailsClosedWithoutOptIn(t *testing.T) {
	executor := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	executor.SetGitHubCredentialBroker(&fakeGitHubCredentialLeaseIssuer{lease: gitcredentials.Lease{Token: "opaque-lease"}}, "https://kandev.example/api/github/credentials/resolve")
	req := &LaunchAgentRequest{
		TaskID: "task-1", WorkspaceID: "workspace-1", SessionID: "session-1",
		ExecutorType: string(models.ExecutorTypeWorktree), Env: map[string]string{},
	}

	err := executor.configureGitCredentialBrokerForRepositories(context.Background(), req, []*repoInfo{httpPluginRepositoryInfo()})
	if err == nil {
		t.Fatal("configureGitCredentialBrokerForRepositories() error = nil, want HTTP policy rejection")
	}
}

func TestRemoveManagedGitCredentialsRemovesHTTPHelpers(t *testing.T) {
	req := &LaunchAgentRequest{Env: map[string]string{
		"GIT_CONFIG_COUNT":                  "3",
		"GIT_CONFIG_KEY_0":                  "credential.http://forge.internal:3000.helper",
		"GIT_CONFIG_VALUE_0":                "",
		"GIT_CONFIG_KEY_1":                  "credential.http://forge.internal:3000.helper",
		"GIT_CONFIG_VALUE_1":                gitCredentialHelper,
		"GIT_CONFIG_KEY_2":                  "credential.http://gitlab.example.helper",
		"GIT_CONFIG_VALUE_2":                gitLabCredentialHelper,
		"KANDEV_GITHUB_CREDENTIAL_PROTOCOL": "http",
	}}
	if err := removeManagedGitCredentials(req); err != nil {
		t.Fatalf("removeManagedGitCredentials() error = %v", err)
	}
	config := indexedGitConfig(req.Env)
	if _, found := config["credential.http://forge.internal:3000.helper"]; found {
		t.Fatalf("managed HTTP helper survived cleanup: %v", config)
	}
	if config["credential.http://gitlab.example.helper"] != gitLabCredentialHelper {
		t.Fatalf("GitLab helper was removed: %v", config)
	}
	if _, found := req.Env["KANDEV_GITHUB_CREDENTIAL_PROTOCOL"]; found {
		t.Fatal("credential protocol env survived cleanup")
	}
}

func indexedGitConfig(env map[string]string) map[string]string {
	result := map[string]string{}
	count, _ := strconv.Atoi(env["GIT_CONFIG_COUNT"])
	for index := 0; index < count; index++ {
		key := env["GIT_CONFIG_KEY_"+strconv.Itoa(index)]
		value := env["GIT_CONFIG_VALUE_"+strconv.Itoa(index)]
		if key != "" {
			result[key] = value
		}
	}
	return result
}
