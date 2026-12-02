package gitcredentials

import (
	"context"
	"errors"
	"testing"
)

func TestResolveRepositoryIdentityHTTPRequiresPluginOptIn(t *testing.T) {
	input := RepositoryIdentityInput{
		RepositoryID: "repo-1", Provider: "forgejo", ProviderHost: "http://forge.example:3000",
		RemoteURL: "http://forge.example:3000/team/widgets.git",
	}
	if _, err := ResolveRepositoryIdentity(input); err == nil {
		t.Fatal("ResolveRepositoryIdentity() accepted HTTP without opt-in")
	}

	input.AllowInsecureHTTP = true
	identity, err := ResolveRepositoryIdentity(input)
	if err != nil {
		t.Fatalf("ResolveRepositoryIdentity() with opt-in error = %v", err)
	}
	if identity.Scheme != "http" || identity.Host != "forge.example:3000" || identity.Path != "/team/widgets.git" {
		t.Fatalf("identity = %#v, want http forge.example:3000 /team/widgets.git", identity)
	}
}

func TestResolveRepositoryIdentityRejectsHTTPForGitHubAndEmptyProvider(t *testing.T) {
	for _, provider := range []string{"github", ""} {
		t.Run(provider, func(t *testing.T) {
			_, err := ResolveRepositoryIdentity(RepositoryIdentityInput{
				RepositoryID: "repo-1", Provider: provider, ProviderHost: "http://forge.example:3000",
				RemoteURL: "http://forge.example:3000/team/widgets.git", AllowInsecureHTTP: true,
			})
			if err == nil {
				t.Fatalf("ResolveRepositoryIdentity() provider %q accepted HTTP", provider)
			}
		})
	}
}

func TestResolveRepositoryIdentityNeverRewritesSSHToHTTP(t *testing.T) {
	_, err := ResolveRepositoryIdentity(RepositoryIdentityInput{
		RepositoryID: "repo-1", Provider: "forgejo", ProviderHost: "http://forge.example:3000",
		RemoteURL: "git@forge.example:team/widgets.git", AllowInsecureHTTP: true,
	})
	if err == nil {
		t.Fatal("ResolveRepositoryIdentity() canonicalized SSH against an HTTP origin")
	}
}

func TestResolveRepositoryIdentityHTTPSKeepsHTTPScheme(t *testing.T) {
	identity, err := ResolveRepositoryIdentity(RepositoryIdentityInput{
		RepositoryID: "repo-1", Provider: "forgejo", ProviderHost: "https://forge.example:3000",
		RemoteURL: "https://forge.example:3000/team/widgets.git",
	})
	if err != nil {
		t.Fatalf("ResolveRepositoryIdentity() error = %v", err)
	}
	if identity.Scheme != "https" {
		t.Fatalf("identity.Scheme = %q, want https", identity.Scheme)
	}
}

func TestBrokerSchemeScopedLeases(t *testing.T) {
	provider := &rotatingProvider{binding: "generation-1", username: "user", secret: "secret"}
	broker := NewBroker(provider, &recordingAuthorizer{})

	httpScope := testScope()
	httpScope.Scheme = "http"
	httpLease, err := broker.Issue(t.Context(), httpScope)
	if err != nil {
		t.Fatalf("Issue(http) error = %v", err)
	}
	httpsScope := testScope()
	httpsLease, err := broker.Issue(t.Context(), httpsScope)
	if err != nil {
		t.Fatalf("Issue(https) error = %v", err)
	}

	crossScheme := testRedemption(httpLease.Token)
	crossScheme.Scheme = "https"
	if _, err := broker.Redeem(t.Context(), crossScheme); !errors.Is(err, ErrScopeDenied) {
		t.Fatalf("Redeem(http lease as https) error = %v, want ErrScopeDenied", err)
	}
	httpRedemption := testRedemption(httpLease.Token)
	httpRedemption.Scheme = "http"
	if _, err := broker.Redeem(t.Context(), httpRedemption); err != nil {
		t.Fatalf("Redeem(http lease) error = %v", err)
	}

	broker.RevokeProviderScheme("bitbucket", "http")
	if _, err := broker.Redeem(t.Context(), httpRedemption); !errors.Is(err, ErrLeaseInvalid) {
		t.Fatalf("Redeem(http lease after scheme revoke) error = %v, want invalid lease", err)
	}
	if _, err := broker.Redeem(t.Context(), testRedemption(httpsLease.Token)); err != nil {
		t.Fatalf("Redeem(https lease after http revoke) error = %v", err)
	}
}

func TestBrokerOmittedSchemeDefaultsToHTTPS(t *testing.T) {
	provider := &rotatingProvider{binding: "generation-1", username: "user", secret: "secret"}
	broker := NewBroker(provider, &recordingAuthorizer{})
	lease, err := broker.Issue(t.Context(), testScope())
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}
	request := testRedemption(lease.Token)
	request.Scheme = "https"
	if _, err := broker.Redeem(t.Context(), request); err != nil {
		t.Fatalf("Redeem() with pre-upgrade https redemption error = %v", err)
	}
	if _, err := broker.Redeem(t.Context(), testRedemption(lease.Token)); err != nil {
		t.Fatalf("Redeem() with omitted redemption scheme error = %v", err)
	}
}

type schemeToggleAuthorizer struct{ allowHTTP bool }

func (a *schemeToggleAuthorizer) AuthorizeGitCredential(_ context.Context, scope Scope) error {
	if normalizedScheme(scope.Scheme) == "http" && !a.allowHTTP {
		return ErrScopeDenied
	}
	return nil
}

func TestRunningSessionHTTPLeaseFailsClosedAfterDisable(t *testing.T) {
	provider := &rotatingProvider{binding: "generation-1", username: "user", secret: "secret"}
	authorizer := &schemeToggleAuthorizer{allowHTTP: true}
	signer, err := NewReissueCapabilitySigner("stable-test-key")
	if err != nil {
		t.Fatalf("NewReissueCapabilitySigner() error = %v", err)
	}
	broker := NewBroker(provider, authorizer)
	broker.SetReissueCapabilitySigner(signer)

	httpScope := testScope()
	httpScope.Scheme = "http"
	httpLease, httpCapability, err := broker.IssueWithReissueCapability(t.Context(), httpScope)
	if err != nil {
		t.Fatalf("IssueWithReissueCapability(http) error = %v", err)
	}
	httpsLease, err := broker.Issue(t.Context(), testScope())
	if err != nil {
		t.Fatalf("Issue(https) error = %v", err)
	}
	httpRedemption := testRedemption(httpLease.Token)
	httpRedemption.Scheme = "http"
	if _, err := broker.Redeem(t.Context(), httpRedemption); err != nil {
		t.Fatalf("Redeem(http) while enabled error = %v", err)
	}
	if _, err := broker.Redeem(t.Context(), testRedemption(httpsLease.Token)); err != nil {
		t.Fatalf("Redeem(https) while enabled error = %v", err)
	}

	authorizer.allowHTTP = false
	broker.RevokeProviderScheme("bitbucket", "http")
	if _, err := broker.Redeem(t.Context(), httpRedemption); err == nil {
		t.Fatal("Redeem(http) succeeded after disable")
	}
	if _, err := broker.Reissue(t.Context(), ReissueRequest{
		Capability: httpCapability.Token, TaskID: "task-1", SessionID: "session-1",
		RepositoryID: "repository-1", Scheme: "http", Host: "bitbucket.example", Path: "/scm/ENG/widgets.git",
	}); err == nil {
		t.Fatal("Reissue(http) succeeded after disable")
	}
	if _, err := broker.Redeem(t.Context(), testRedemption(httpsLease.Token)); err != nil {
		t.Fatalf("Redeem(https) after HTTP disable error = %v", err)
	}
}
