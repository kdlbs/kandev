package executor

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/gitcredentials"
	"github.com/kandev/kandev/internal/githubauth"
	"github.com/kandev/kandev/internal/task/models"
)

type accountDenyingIssuer struct {
	fakeGitHubCredentialLeaseIssuer
}

func (i *accountDenyingIssuer) Issue(ctx context.Context, scope gitcredentials.Scope) (gitcredentials.Lease, error) {
	if scope.AccountScope {
		return gitcredentials.Lease{}, gitcredentials.ErrScopeDenied
	}
	return i.fakeGitHubCredentialLeaseIssuer.Issue(ctx, scope)
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28
// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.30
func TestRepositoryTaskAccountCredentialScope(t *testing.T) {
	for _, tc := range []struct {
		name        string
		method      string
		env         map[string]string
		denyAccount bool
		want        bool
	}{
		{name: "gh cli", method: "gh_cli", want: true},
		{name: "pat", method: "pat", want: true},
		{name: "app", method: "github_app_installation"},
		{name: "legacy", method: "legacy_shared"},
		{name: "explicit token", method: "gh_cli", env: map[string]string{envGHToken: "profile"}},
		{name: "unauthorized", method: "gh_cli", denyAccount: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newMockRepository()
			repo.sessions["session"] = &models.TaskSession{
				ID: "session", TaskID: "task", ExecutorID: "executor", State: models.TaskSessionStateStarting,
			}
			exec := newTestExecutor(t, &mockAgentManager{}, repo)
			issuer := &accountDenyingIssuer{}
			issuer.lease = gitcredentials.Lease{Token: "opaque"}
			if tc.denyAccount {
				exec.SetGitHubCredentialBroker(issuer, "https://example.org/resolve")
			} else {
				exec.SetGitHubCredentialBroker(&issuer.fakeGitHubCredentialLeaseIssuer, "https://example.org/resolve")
			}
			exec.SetTaskGitCredentialPolicyResolver(fakeTaskGitCredentialPolicyResolver{policy: TaskGitCredentialPolicy{
				Mode: "managed", WorkspaceMethod: tc.method, WorkspaceHost: "https://github.com", Generation: 2,
			}})
			req := &LaunchAgentRequest{
				TaskID: "task", SessionID: "session", WorkspaceID: "workspace",
				ExecutorType: string(models.ExecutorTypeWorktree), Env: tc.env,
			}
			// The explicit token is for the host, so repository leases are skipped too.
			infos := []*repoInfo{{RepositoryID: "repo", Repository: &models.Repository{
				ID: "repo", Provider: gitHubProviderID, RemoteURL: "https://github.com/acme/widgets.git",
			}}}

			if err := exec.configureGitCredentialBrokerForRepositories(t.Context(), req, infos); err != nil {
				t.Fatal(err)
			}
			var scopes []githubCredentialScope
			if raw := req.Env[githubauth.CredentialScopesEnv]; raw != "" {
				if err := json.Unmarshal([]byte(raw), &scopes); err != nil {
					t.Fatal(err)
				}
			}
			got := len(scopes) > 0 && scopes[len(scopes)-1].AccountScope
			if got != tc.want {
				t.Fatalf("account scope = %t, want %t: %+v", got, tc.want, scopes)
			}
			if len(tc.env) == 0 && (len(scopes) == 0 || scopes[0].RepositoryID != "repo" || req.Env[githubauth.CredentialRepositoryEnv] != "repo") {
				t.Fatalf("repository lease must stay primary: %+v", scopes)
			}
			if tc.want && (issuer.request.ExecutorID != "executor" || issuer.request.Generation != 2 || issuer.request.RepositoryID != "") {
				t.Fatalf("account lease request = %+v", issuer.request)
			}
		})
	}
}
