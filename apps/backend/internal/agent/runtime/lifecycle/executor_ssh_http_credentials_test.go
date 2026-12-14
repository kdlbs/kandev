package lifecycle

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/githubauth"
)

func TestRewriteSSHManagedGitCredentialHelpersMatchesHTTP(t *testing.T) {
	env := map[string]string{
		"GIT_CONFIG_KEY_0":   "credential.http://forge.internal:3000.helper",
		"GIT_CONFIG_VALUE_0": githubauth.ManagedGitCredentialHelper,
		"GIT_CONFIG_KEY_1":   "credential.http://gitlab.example.helper",
		"GIT_CONFIG_VALUE_1": `!f() { echo "password=$GITLAB_TOKEN"; }; f`,
	}
	found := rewriteSSHManagedGitCredentialHelpers(env, 2, true, "/opt/agentctl")
	if !found {
		t.Fatal("managed HTTP helper was not recognized")
	}
	if env["GIT_CONFIG_VALUE_0"] == githubauth.ManagedGitCredentialHelper ||
		env["GIT_CONFIG_VALUE_0"] != gitCredentialHelperCommand("/opt/agentctl") {
		t.Fatalf("managed HTTP helper = %q, want the agentctl command", env["GIT_CONFIG_VALUE_0"])
	}
	if env["GIT_CONFIG_VALUE_1"] != `!f() { echo "password=$GITLAB_TOKEN"; }; f` {
		t.Fatalf("GitLab helper was rewritten: %q", env["GIT_CONFIG_VALUE_1"])
	}
}
