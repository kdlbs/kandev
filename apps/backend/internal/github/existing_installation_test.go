package github

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.1, AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6
func TestExistingAppInstallationStartHostPolicy(t *testing.T) {
	for _, host := range []string{"github.com", "acme.ghe.com", "git.example.com"} {
		t.Run(host, func(t *testing.T) {
			store := &oauthFlowMemoryStore{}
			flows := NewOAuthFlowManager(store)
			installation := NewAppInstallationService(AppInstallationConfig{
				RegistrationID: "registration-test", Slug: "test-app", ClientID: "client-id", GitHubHost: host,
				CallbackURL: "https://kandev.example/callback",
			}, flows, &appInstallationMemoryStore{}, nil, nil)
			target := int64(77)
			start, err := installation.Start(t.Context(), "workspace-1", "alice", AppInstallationOptions{InstallationID: &target})
			require.NoError(t, err)
			entry, err := url.Parse(start.URL)
			require.NoError(t, err)
			require.Equal(t, host, entry.Host)
			require.Equal(t, "/login/oauth/authorize", entry.Path)
			require.Equal(t, "client-id", entry.Query().Get("client_id"))
			require.Equal(t, "https://kandev.example/callback", entry.Query().Get("redirect_uri"))
			require.Equal(t, start.State, entry.Query().Get("state"))
			saved := store.flows[stateDigest(start.State)]
			require.Equal(t, int64(77), *saved.TargetInstallationID)
			if host == "git.example.com" {
				require.Equal(t, OAuthPolicyConfidentialCode, saved.OAuthPolicy)
				require.Empty(t, entry.Query().Get("code_challenge"))
				require.Empty(t, saved.PKCEVerifier)
			} else {
				require.Equal(t, OAuthPolicyPKCES256, saved.OAuthPolicy)
				require.NotEmpty(t, entry.Query().Get("code_challenge"))
				require.Equal(t, "S256", entry.Query().Get("code_challenge_method"))
				require.NotEmpty(t, saved.PKCEVerifier)
			}
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.2, AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.7
func TestExistingAppInstallationVerification(t *testing.T) {
	for _, test := range []string{"valid", "conflicting-installation", "missing-code", "missing-pkce", "access-error", "wrong-app", "suspended"} {
		t.Run(test, func(t *testing.T) {
			memory := &appInstallationMemoryStore{}
			flowsStore := &oauthFlowMemoryStore{}
			oauth := &fakeGitHubAppOAuth{tokens: GitHubOAuthTokens{AccessToken: "fixture-token"}, user: GitHubOAuthUser{ID: 11, Login: "alice"}, canAccess: true}
			app := &fakeAppInstallationVerifier{installation: AppInstallation{ID: 77, AccountLogin: "acme", AccountType: "Organization"}}
			service := NewAppInstallationService(AppInstallationConfig{RegistrationID: "registration-test", Slug: "test-app", ClientID: "client-id", CallbackURL: "https://kandev.example/callback"}, NewOAuthFlowManager(flowsStore), memory, app, oauth)
			target := int64(77)
			start, err := service.Start(t.Context(), "workspace-1", "alice", AppInstallationOptions{InstallationID: &target})
			require.NoError(t, err)
			callback := AppInstallationCallback{State: start.State, Code: "code"}
			switch test {
			case "conflicting-installation":
				callback.InstallationID = 41
			case "missing-code":
				callback.Code = ""
			case "missing-pkce":
				flowsStore.flows[stateDigest(start.State)].PKCEVerifier = ""
			case "access-error":
				oauth.accessErr = errors.New("fixture failure")
			case "wrong-app":
				app.installation.ID = 41
			case "suspended":
				now := time.Now()
				app.installation.SuspendedAt = &now
			}
			_, err = service.Complete(context.Background(), callback)
			if test != "valid" && test != "suspended" {
				require.ErrorIs(t, err, ErrInstallationAssociationUnverified)
				require.Nil(t, memory.connection)
			} else {
				require.NoError(t, err)
				require.Equal(t, int64(77), *memory.connection.InstallationID)
				require.NotEmpty(t, oauth.verifier)
				expected := ConnectionStatusActive
				if test == "suspended" {
					expected = ConnectionStatusSuspended
				}
				require.Equal(t, expected, memory.connection.Status)
			}
			_, err = service.Complete(t.Context(), callback)
			require.ErrorIs(t, err, ErrOAuthStateInvalid)
		})
	}
}

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.6
func TestExistingAppInstallationCompatibility(t *testing.T) {
	flowsStore := &oauthFlowMemoryStore{}
	oauth := &fakeGitHubAppOAuth{tokens: GitHubOAuthTokens{AccessToken: "fixture-token"}, user: GitHubOAuthUser{ID: 11, Login: "alice"}, canAccess: true}
	service := NewAppInstallationService(AppInstallationConfig{RegistrationID: "registration-test", Slug: "test-app", CallbackURL: "https://kandev.example/callback"}, NewOAuthFlowManager(flowsStore), &appInstallationMemoryStore{}, &fakeAppInstallationVerifier{installation: AppInstallation{ID: 77}}, oauth)
	start, err := service.Start(t.Context(), "workspace-1", "alice")
	require.NoError(t, err)
	require.True(t, strings.Contains(start.URL, "/apps/test-app/installations/new?"))
	require.Nil(t, flowsStore.flows[stateDigest(start.State)].TargetInstallationID)
	_, err = service.Complete(t.Context(), AppInstallationCallback{State: start.State, Code: "code"})
	require.ErrorIs(t, err, ErrInstallationAssociationUnverified)
	require.Empty(t, oauth.exchangeCode)
	start, err = service.Start(t.Context(), "workspace-1", "alice")
	require.NoError(t, err)
	_, err = service.Complete(t.Context(), AppInstallationCallback{State: start.State, Code: "code", InstallationID: 77})
	require.NoError(t, err)
	require.Empty(t, oauth.verifier)
}
