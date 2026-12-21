package workflowsync

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const gitHandlerTarget = "/api/v1/workflow-sync/config?workspace_id=ws-1"

// @covers AC-INTEGRATIONS-GIT-SYNC-SOURCE-001.1, AC-INTEGRATIONS-GIT-SYNC-SOURCE-003.1
func TestHandlers_SetConfig_GitRoundtrip(t *testing.T) {
	svc, _ := setupGitTestService(t, nil)
	creds := newFakeCredentialStore()
	svc.SetGitCredentialStore(creds)
	router := newTestRouter(t, svc)

	w := doJSON(t, router, http.MethodPost, gitHandlerTarget, map[string]any{
		"provider":     "git",
		"repo_url":     "https://dev.azure.com/acme/p/_git/repo",
		"git_username": "svc-user",
		"git_token":    "ghp_secret123",
	})
	require.Equal(t, http.StatusOK, w.Code)
	body := w.Body.String()
	assert.Contains(t, body, `"repo_url":"https://dev.azure.com/acme/p/_git/repo"`)
	assert.Contains(t, body, `"git_credential_configured":true`)
	// The credential is write-only: never echoed, never stored in the config.
	assert.NotContains(t, body, "ghp_secret123")
	assert.NotContains(t, body, "git_token")
	assert.NotContains(t, body, "git_username")
	assert.Contains(t, creds.values, GitCredentialSecretID("ws-1"))

	w = doJSON(t, router, http.MethodGet, gitHandlerTarget, nil)
	require.Equal(t, http.StatusOK, w.Code)
	body = w.Body.String()
	assert.Contains(t, body, `"git_credential_configured":true`)
	assert.NotContains(t, body, "ghp_secret123")
	assert.NotContains(t, body, "git_token")
	assert.NotContains(t, body, "git_username")

	// Removing the config deletes the secret.
	w = doJSON(t, router, http.MethodDelete, gitHandlerTarget, nil)
	require.Equal(t, http.StatusOK, w.Code)
	cfg, err := svc.GetConfigForWorkspace(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.Nil(t, cfg)
	assert.Empty(t, creds.values)
}

func TestHandlers_SetConfig_GitValidation(t *testing.T) {
	svc, _ := setupGitTestService(t, nil)
	router := newTestRouter(t, svc)

	for _, payload := range []map[string]any{
		{"provider": "git", "repo_url": "http://example.com/repo"},
		{"provider": "git", "repo_url": "git://example.com/repo"},
		{"provider": "git", "repo_url": "https://user:pass@example.com/repo"},
		{"provider": "git", "repo_url": "https://user@example.com/repo"},
		{"provider": "git", "repo_url": gitTestRepoURL, "repo_owner": "acme"},
		{"provider": "git"},
	} {
		w := doJSON(t, router, http.MethodPost, gitHandlerTarget, payload)
		assert.Equal(t, http.StatusBadRequest, w.Code, fmt.Sprint(payload))
	}

	for _, raw := range []string{
		"ssh://git@ssh.dev.azure.com:22/v3/org/proj/_git/repo",
		"git@github.com:org/repo.git",
		"https://example.com/org/repo.git",
	} {
		w := doJSON(t, router, http.MethodPost, gitHandlerTarget, map[string]any{
			"provider": "git", "repo_url": raw,
		})
		require.Equal(t, http.StatusOK, w.Code, raw)
	}
}
