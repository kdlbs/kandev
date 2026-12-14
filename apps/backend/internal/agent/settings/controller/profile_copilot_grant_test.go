package controller

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
)

type recordingCopilotProbeResolver struct {
	access    string
	revision  string
	err       error
	calls     int
	workspace string
	grant     string
}

func (r *recordingCopilotProbeResolver) ResolveCopilotGrantForProbe(
	_ context.Context,
	workspaceID, grantID string,
) (string, string, error) {
	r.calls++
	r.workspace = workspaceID
	r.grant = grantID
	return r.access, r.revision, r.err
}

func TestProfileProbeUsesBackendCredentialAuthority(t *testing.T) {
	ctrl, repo, ctx, _, _ := newProviderTestController(t)
	ctrl.SetWorkspaceAuthorizer(func(_ context.Context, workspaceID string) error {
		if workspaceID == "workspace-1" {
			return nil
		}
		return errors.New("denied")
	})
	copilot := &models.Agent{Name: agents.CopilotACPAgentID}
	if err := repo.CreateAgent(ctx, copilot); err != nil {
		t.Fatal(err)
	}
	profile := &models.AgentProfile{
		AgentID: copilot.ID, Name: "Copilot managed", WorkspaceID: "workspace-1",
		EnvVars: []models.ProfileEnvVar{{Key: copilotAppGrantEnvKey, Value: "cpg_selector"}},
	}
	if err := repo.CreateAgentProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	resolver := &recordingCopilotProbeResolver{access: "ghu_probe_token", revision: "7"}
	ctrl.SetCopilotGrantProbeResolver(resolver)
	utility := &recordingProfileDiscoveryUtility{}
	ctrl.hostUtility = utility

	if _, err := ctrl.FetchProfileDynamicModels(ctx, agents.CopilotACPAgentID, dto.ProfileCapabilityRequest{
		ProfileID: profile.ID, AuthorizationScope: "user-1",
	}); err != nil {
		t.Fatalf("FetchProfileDynamicModels: %v", err)
	}
	if resolver.calls != 1 || resolver.workspace != "workspace-1" || resolver.grant != "cpg_selector" {
		t.Fatalf("resolver = %d, %q, %q", resolver.calls, resolver.workspace, resolver.grant)
	}
	request := utility.request.Context
	if request.Env["COPILOT_GITHUB_TOKEN"] != "ghu_probe_token" {
		t.Fatalf("probe token = %q", request.Env["COPILOT_GITHUB_TOKEN"])
	}
	if _, ok := request.Env[copilotAppGrantEnvKey]; ok {
		t.Fatal("probe env retained the grant selector")
	}
	if request.CredentialIdentity != "cpg_selector" || request.CredentialRevision != "7" {
		t.Fatalf("credential identity/revision = %q/%q", request.CredentialIdentity, request.CredentialRevision)
	}
}

func TestProfileProbeRejectsUnauthorizedWorkspaceOrGrant(t *testing.T) {
	ctrl, repo, ctx, _, _ := newProviderTestController(t)
	copilot := &models.Agent{Name: agents.CopilotACPAgentID}
	if err := repo.CreateAgent(ctx, copilot); err != nil {
		t.Fatal(err)
	}
	profile := &models.AgentProfile{
		AgentID: copilot.ID, Name: "Copilot managed", WorkspaceID: "workspace-1",
		EnvVars: []models.ProfileEnvVar{{Key: copilotAppGrantEnvKey, Value: "cpg_selector"}},
	}
	if err := repo.CreateAgentProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	utility := &recordingProfileDiscoveryUtility{}
	ctrl.hostUtility = utility
	if _, err := ctrl.FetchProfileDynamicModels(ctx, agents.CopilotACPAgentID, dto.ProfileCapabilityRequest{
		ProfileID: profile.ID, AuthorizationScope: "user-1",
	}); !errors.Is(err, ErrProfileDiscoveryMissing) {
		t.Fatalf("workspace-free authorizer error = %v", err)
	}
	if utility.called {
		t.Fatal("probe launched without workspace authority")
	}

	ctrl.SetWorkspaceAuthorizer(func(context.Context, string) error { return nil })
	ctrl.SetCopilotGrantProbeResolver(&recordingCopilotProbeResolver{err: errors.New("revoked")})
	if _, err := ctrl.FetchProfileDynamicModels(ctx, agents.CopilotACPAgentID, dto.ProfileCapabilityRequest{
		ProfileID: profile.ID, AuthorizationScope: "user-1",
	}); !errors.Is(err, ErrInvalidProfileDiscovery) {
		t.Fatalf("revoked grant error = %v", err)
	}
	if utility.called {
		t.Fatal("probe launched for a revoked grant")
	}
}
