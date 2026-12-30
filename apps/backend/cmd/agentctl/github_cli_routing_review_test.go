package main

import (
	"context"
	"io"
	"strings"
	"testing"
)

// shimRouteLease runs the shim with the given scopes and returns the lease it redeemed.
func shimRouteLease(t *testing.T, scopes, ghRepo, ghHost string, args []string) (string, error) {
	t.Helper()
	var requests []githubBrokerResolveRequest
	env, client := accountBroker(t, &requests, false)
	env[envGitHubCredentialScopes] = scopes
	env["GH_REPO"] = ghRepo
	env["GH_HOST"] = ghHost
	err := runGitHubCLIShim(
		t.Context(), args, strings.NewReader(""), io.Discard, io.Discard,
		lookupEnv(env), func() []string { return envMap(env) }, client, "/shim",
		func(string, string) (string, error) { return "/usr/bin/gh", nil },
		func(context.Context, string, []string, []string, io.Reader, io.Writer, io.Writer) error { return nil },
	)
	if err != nil {
		if len(requests) != 0 {
			t.Fatalf("failed run still redeemed %+v", requests)
		}
		return "", err
	}
	if len(requests) != 1 {
		t.Fatalf("requests = %+v, want one redemption", requests)
	}
	return requests[0].Lease, nil
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28
func TestGitHubCLIShimRoutesRepositoryOperandToAttachedLease(t *testing.T) {
	lease, err := shimRouteLease(t, twoRepositoryAccountScopes, "other/sdk", "github.com",
		[]string{"repo", "view", "acme/gadgets"})
	if err != nil || lease != "gadgets-lease" {
		t.Fatalf("lease = %q, err = %v; want gadgets-lease, because the operand names the attached repository", lease, err)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28
func TestGitHubCLIShimMatchesAPIHostCaseInsensitively(t *testing.T) {
	lease, err := shimRouteLease(t, twoRepositoryAccountScopes, "other/sdk", "github.com",
		[]string{"api", "https://API.github.com/repos/acme/widgets/pulls"})
	if err != nil || lease != "widgets-lease" {
		t.Fatalf("lease = %q, err = %v; want widgets-lease for an uppercase API host", lease, err)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28
func TestGitHubCLIShimKeepsLiteralRepositoryWithQueryPlaceholder(t *testing.T) {
	lease, err := shimRouteLease(t, twoRepositoryAccountScopes, "other/sdk", "github.com",
		[]string{"api", "repos/acme/widgets/contents/README.md?ref={branch}"})
	if err != nil || lease != "widgets-lease" {
		t.Fatalf("lease = %q, err = %v; want widgets-lease when only the query has a placeholder", lease, err)
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29
func TestGitHubCLIShimAccountFallbackRequiresEffectiveHost(t *testing.T) {
	const enterpriseScopes = `[
		{"lease":"enterprise-lease","task_id":"task-1","session_id":"session-1","repository_id":"repo-1","owner":"acme","repo":"widgets","host":"github.enterprise.example","path":"/acme/widgets.git"},
		{"account_scope":true,"lease":"account-lease","task_id":"task-1","session_id":"session-1","host":"github.com","protocol":"https"}
	]`
	// GH_HOST selects the enterprise host, so the account lease for github.com must not
	// redeem: the shim would overwrite GH_HOST and write to a same-named github.com repository.
	lease, err := shimRouteLease(t, enterpriseScopes, "", "github.enterprise.example",
		[]string{"api", "-X", "POST", "repos/other/sdk/issues"})
	if err == nil {
		t.Fatalf("lease = %q; account fallback crossed from the effective host to github.com", lease)
	}
}
