package backendapp

import (
	"context"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/gitcredentials"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func gitCredentialScopePluginRepository(
	provider, providerHost, remoteURL string,
) *fakeGitHubBrokerTaskRepository {
	return gitCredentialScopeTaskRepository(&taskmodels.Repository{
		ID: "repository-1", WorkspaceID: "workspace-1", Provider: provider,
		ProviderHost: providerHost, RemoteURL: remoteURL,
	})
}

func pluginScope(provider, scheme, host, path string) gitcredentials.Scope {
	return gitcredentials.Scope{
		ProviderID: provider, WorkspaceID: "workspace-1", TaskID: "task-1", SessionID: "session-1",
		RepositoryID: "repository-1", Scheme: scheme, Host: host, Path: path,
	}
}

func TestBrokerScopeAuthorizerAdmitsHTTPOnlyWithLiveOptIn(t *testing.T) {
	repo := gitCredentialScopePluginRepository(
		"forgejo", "http://Forge.Internal:80", "http://Forge.Internal:80/team/widgets.git",
	)
	allow := true
	authorizer := &githubBrokerScopeAuthorizer{
		repo:                     repo,
		pluginInsecureHTTPPolicy: func(string) bool { return allow },
	}

	if err := authorizer.AuthorizeGitCredential(
		context.Background(), pluginScope("forgejo", "http", "forge.internal", "/team/widgets.git"),
	); err != nil {
		t.Fatalf("opted-in HTTP authorization error = %v", err)
	}

	allow = false
	if err := authorizer.AuthorizeGitCredential(
		context.Background(), pluginScope("forgejo", "http", "forge.internal", "/team/widgets.git"),
	); err == nil {
		t.Fatal("HTTP authorization succeeded after opt-in was disabled")
	}
}

func TestBrokerScopeAuthorizerRejectsSchemeAndHostMismatch(t *testing.T) {
	repo := gitCredentialScopePluginRepository(
		"forgejo", "http://forge.internal:3000", "http://forge.internal:3000/team/widgets.git",
	)
	authorizer := &githubBrokerScopeAuthorizer{
		repo:                     repo,
		pluginInsecureHTTPPolicy: func(string) bool { return true },
	}
	for name, scope := range map[string]gitcredentials.Scope{
		"HTTPS for HTTP repository": pluginScope("forgejo", "https", "forge.internal:3000", "/team/widgets.git"),
		"wrong port":                pluginScope("forgejo", "http", "forge.internal:3001", "/team/widgets.git"),
		"wrong path":                pluginScope("forgejo", "http", "forge.internal:3000", "/team/other.git"),
		"embedded default port":     pluginScope("forgejo", "http", "forge.internal", "/team/widgets.git"),
	} {
		t.Run(name, func(t *testing.T) {
			if err := authorizer.AuthorizeGitCredential(context.Background(), scope); err == nil {
				t.Fatal("AuthorizeGitCredential() error = nil, want scope denial")
			}
		})
	}
}

func TestBrokerScopeAuthorizerRejectsGitHubHTTPEvenWhenOptedIn(t *testing.T) {
	repo := gitCredentialScopeTaskRepository(&taskmodels.Repository{
		ID: "repository-1", WorkspaceID: "workspace-1", Provider: "github",
		ProviderHost: "http://github.com", RemoteURL: "http://github.com/acme/widgets.git",
	})
	authorizer := &githubBrokerScopeAuthorizer{
		repo:                     repo,
		pluginInsecureHTTPPolicy: func(string) bool { return true },
	}
	if err := authorizer.AuthorizeGitCredential(
		context.Background(), pluginScope("github", "http", "github.com", "/acme/widgets.git"),
	); err == nil {
		t.Fatal("AuthorizeGitCredential() accepted HTTP for GitHub")
	}
}
