package backendapp

import (
	"context"
	"encoding/json"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
	"testing"
)

// @covers AC-WORKSPACES-ORG-SECRETS-001.3
func TestOrgReviewProxyReferencesHideWorkspaceIdentity(t *testing.T) {
	f := newSecretReferenceFixture()
	f.executors = []*models.ExecutorProfile{{ID: "proxy", Name: "Proxy", Config: map[string]string{remoteauth.LLMProxyBindingsConfigKey: `{"codex-acp":{"mode":"a1_static","credentials":[{"route_id":"/openai","secret_id":"secret","workspace_id":"private-workspace-id"}]}}`}}}
	checker := secretReferenceChecker{agents: f, tasks: f, automations: f, authorizeWorkspace: func(context.Context, string) error { return repoerrors.ErrWorkspaceNotFound }}
	refs, err := checker.list(t.Context(), "secret")
	require.NoError(t, err)
	var found []secrets.Reference
	for _, ref := range refs {
		if ref.Kind == "executor_profile" && ref.ID == "proxy" {
			found = append(found, ref)
		}
	}
	require.Len(t, found, 1, "redaction must retain the deletion blocker")
	body, err := json.Marshal(found)
	require.NoError(t, err)
	require.NotContains(t, string(body), "private-workspace-id")
	require.Contains(t, found[0].Key, "/openai")
}

// @covers AC-WORKSPACES-ORG-SECRETS-002.3
func TestOrgReviewCompatibilityInstallsAuthorityCallback(t *testing.T) {
	f := newSharedMCPFixture(t)
	agent := agents.NewClaudeACP()
	validator := &taskAgentExecutorCompatibilityValidator{profiles: compatibilityAgentReaderStub{agent: &settingsmodels.Agent{Name: agent.ID()}}, agentRegistry: newCompatibilityRegistry(t, agent), secrets: f.store}
	denied := false
	calls := 0
	validator.SetOrgSecretValidator(func(_ context.Context, id, wid string) (bool, error) {
		require.Equal(t, "org-secret:credential", id)
		require.Equal(t, "workspace", wid)
		calls++
		if denied {
			return true, secrets.ErrOrgSecretNotPermitted
		}
		return true, nil
	})
	ctx := models.WithExecutorWorkspace(authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleAdmin}), "workspace")
	profile := &settingsmodels.AgentProfile{ID: "profile", AgentID: "agent-row", EnvVars: []models.ProfileEnvVar{{Key: "ANTHROPIC_API_KEY", SecretID: "org-secret:credential"}}}
	remote := &models.Executor{ID: "ssh", Type: models.ExecutorTypeSSH, Status: models.ExecutorStatusActive}
	require.NoError(t, validator.ValidateAgentProfileForExecutor(ctx, profile, remote, &models.ExecutorProfile{}))
	denied = true
	require.ErrorIs(t, validator.ValidateAgentProfileForExecutor(ctx, profile, remote, &models.ExecutorProfile{}), remoteauth.ErrAdmissionRefused)
	require.Equal(t, 2, calls)
}
