package repoclone

import (
	"context"
	"testing"
)

type staticGitCredentialProvider struct{}

func (staticGitCredentialProvider) ResolveGitCredential(
	context.Context, GitCredentialRequest,
) (username, password string, err error) {
	return "oauth2", "token", nil
}

func TestWorkspaceCloneAuthCanonicalizesHTTPOrigin(t *testing.T) {
	cloner := &Cloner{credentials: staticGitCredentialProvider{}}
	cloner.SetPluginInsecureHTTPPolicy(func(provider string) bool { return provider == "forgejo" })

	cloneURL, auth, err := cloner.workspaceCloneAuthRequest(context.Background(), GitCredentialRequest{
		WorkspaceID: "workspace-1", Provider: "forgejo", ProviderHost: "http://Forge.Internal:80",
		CloneURL: "http://Forge.Internal:80/team/widgets.git", Owner: "team", Name: "widgets",
	}, "", "")
	if err != nil {
		t.Fatalf("workspaceCloneAuthRequest() error = %v", err)
	}
	if cloneURL != "http://Forge.Internal:80/team/widgets.git" {
		t.Fatalf("clone URL = %q, want the original remote", cloneURL)
	}
	if auth == nil || auth.origin != "http://forge.internal" {
		t.Fatalf("clone auth origin = %#v, want canonical http://forge.internal", auth)
	}
}

func TestWorkspaceCloneAuthCanonicalizesHTTPSDefaultPort(t *testing.T) {
	cloner := &Cloner{credentials: staticGitCredentialProvider{}}

	_, auth, err := cloner.workspaceCloneAuthRequest(context.Background(), GitCredentialRequest{
		WorkspaceID: "workspace-1", Provider: "forgejo", ProviderHost: "https://Forge.Internal:443",
		CloneURL: "https://Forge.Internal:443/team/widgets.git", Owner: "team", Name: "widgets",
	}, "", "")
	if err != nil {
		t.Fatalf("workspaceCloneAuthRequest() error = %v", err)
	}
	if auth == nil || auth.origin != "https://forge.internal" {
		t.Fatalf("clone auth origin = %#v, want canonical https://forge.internal", auth)
	}
}
