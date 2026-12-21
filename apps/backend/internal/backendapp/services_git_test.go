package backendapp

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kandev/kandev/internal/reposync"
)

// The shared gitsync client serves both sync features; the credential lookup
// must reveal the secret from the namespace of the feature that owns the
// source, so one feature's credential can never be sent to the other's host.
func TestGitCredentialSecretID_PicksTheSourceFeatureNamespace(t *testing.T) {
	workflowSync := reposync.Source{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit,
		CredentialIntegration: reposync.CredentialIntegrationWorkflowSync,
	}
	promptSync := reposync.Source{
		WorkspaceID: "ws-1", Provider: reposync.ProviderGit,
		CredentialIntegration: reposync.CredentialIntegrationPromptSync,
	}
	assert.Equal(t, "workflowsync:ws-1:git_credential", gitCredentialSecretID(workflowSync))
	assert.Equal(t, "promptsync:ws-1:git_credential", gitCredentialSecretID(promptSync))
	assert.Equal(t, "workflowsync:ws-1:git_credential",
		gitCredentialSecretID(reposync.Source{WorkspaceID: "ws-1", Provider: reposync.ProviderGit}),
		"an unset namespace keeps the workflow-sync default")
}
