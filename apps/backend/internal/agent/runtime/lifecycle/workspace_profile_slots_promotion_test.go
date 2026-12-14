package lifecycle

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func TestWorkspaceProfileSlotPromotionUsesCurrentBinding(t *testing.T) {
	for _, source := range []string{"rebound", "unbound", "literal", "direct", "removed", "denied direct", "ordinary literal", "legacy unflagged", "joined ensure", "blank shared", "nul shared", "usable shared"} {
		t.Run(source, func(t *testing.T) {
			manager, service, firstID, ctx := orgRuntimeFixture(t, secrets.AccessPolicyOrg)
			replacement, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "promotion-replacement", Value: "synthetic-promotion-token-B", OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg})
			require.NoError(t, err)
			currentID := firstID
			manager.SetWorkspaceProfileSlotResolver(func(_ context.Context, workspace, slot string) (string, error) {
				require.Equal(t, "search", workspace)
				require.Equal(t, "promotion-slot", slot)
				if currentID == "" {
					return "", errors.New("unbound")
				}
				return currentID, nil
			})
			profile := &models.ExecutorProfile{ID: "executor-profile", EnvVars: []models.ProfileEnvVar{{Key: "TEAM_TOKEN", WorkspaceSecretSlotID: "promotion-slot"}}}
			if source == "ordinary literal" || source == "legacy unflagged" {
				profile.EnvVars = []models.ProfileEnvVar{{Key: "TEAM_TOKEN", Value: "synthetic-org-token"}}
			}
			manager.SetExecutorProfileReader(&fakeExecutorProfileReader{
				task:     &models.Task{ID: "promotion-task", WorkspaceID: "search"},
				session:  &models.TaskSession{ID: "promotion-session", TaskID: "promotion-task", State: models.TaskSessionStateRunning, AgentProfileID: "profile-1", ExecutorProfileID: profile.ID},
				profiles: map[string]*models.ExecutorProfile{profile.ID: profile},
			})
			manager.profileResolver = &countingProfileResolver{info: &AgentProfileInfo{ProfileID: "profile-1", AgentName: "auggie"}}
			agent, ok := manager.registry.Get("auggie")
			require.True(t, ok)
			prepared, err := manager.prepareExecutionEnvironment(ctx, "promotion-task", &WorkspaceInfo{WorkspaceID: "search", SessionID: "promotion-session", ExecutorProfileID: profile.ID, ExecutorType: string(models.ExecutorTypeLocal)}, "promotion-execution", "profile-1", agent, nil)
			require.NoError(t, err)
			require.Equal(t, "synthetic-org-token", prepared.env["TEAM_TOKEN"])
			workspace := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(workspace, "preserved.txt"), []byte("preserved"), 0600))
			var observed atomic.Value
			receiver := &promotionEnvironmentReceiver{MockExecutor: &MockExecutor{name: executor.NameStandalone}, t: t, observed: &observed}
			manager.executorRegistry = NewExecutorRegistry(manager.logger)
			manager.executorRegistry.Register(receiver)
			execution := &AgentExecution{ID: "promotion-execution", TaskID: "promotion-task", SessionID: "promotion-session", WorkspaceID: "search", WorkspacePath: workspace, metadata: map[string]interface{}{}, agentctl: nativePromotionClient(t, workspace, prepared.env, &observed)}
			execution.setMetadataValue(metadataPreparedWorkspaceHasSlots, prepared.hasWorkspaceSlots)
			execution.setRuntimeEnvironment(prepared.env)
			require.NoError(t, manager.executionStore.Add(execution))
			currentID = replacement.ID
			expected := "synthetic-promotion-token-B"
			if source == "blank shared" || source == "nul shared" || source == "usable shared" {
				service.SetSharedSecretAuthority(func(context.Context, string, string) (authz.Decision, error) {
					return authz.Decision{Role: authz.WorkspaceRoleOwner, Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleOwner)}, nil
				})
				value := " "
				if source == "nul shared" {
					value = "value\x00bad"
				}
				if source == "usable shared" {
					value = "synthetic-usable-shared"
					expected = value
				}
				shared, err := service.Create(ctx, &secrets.CreateSecretRequest{Name: "promotion-shared", Value: value, OwnerKind: secrets.OwnerKindWorkspace, Scope: secrets.ScopeWorkspace, WorkspaceID: "search", UsePolicy: secrets.UsePolicyOwner})
				require.NoError(t, err)
				currentID = shared.ID
			}

			switch source {
			case "unbound":
				currentID = ""
			case "literal":
				currentID = ""
				expected = "synthetic-promotion-literal-C"
				profile.EnvVars = []models.ProfileEnvVar{{Key: "TEAM_TOKEN", Value: expected}}
			case "direct":
				currentID = ""
				profile.EnvVars = []models.ProfileEnvVar{{Key: "TEAM_TOKEN", SecretID: replacement.ID}}
			case "removed", "legacy unflagged":
				currentID = ""
				profile.EnvVars = nil
			case "denied direct":
				currentID = ""
				profile.EnvVars = []models.ProfileEnvVar{{Key: "TEAM_TOKEN", SecretID: "org-secret:missing"}}
			}
			req := &LaunchRequest{TaskID: execution.TaskID, SessionID: execution.SessionID, WorkspaceID: execution.WorkspaceID, AgentProfileID: "profile-1", EnvironmentResolutionRequired: true, EnvironmentDefinitions: executorProfileEnvironmentDefinitionsFromProfile(profile)}
			if source == "legacy unflagged" {
				req.EnvironmentResolutionRequired = false
			}
			var promoted *AgentExecution
			if source == "joined ensure" {
				entered, release := make(chan struct{}), make(chan struct{})
				ensure := manager.ensureExecutionGroup.DoChan(req.SessionID, func() (interface{}, error) { close(entered); <-release; return execution, nil })
				<-entered
				joinedCtx := &promotionJoinContext{Context: ctx, joined: make(chan struct{})}
				done := make(chan struct{})
				go func() { defer close(done); promoted, err = manager.Launch(joinedCtx, req) }()
				<-joinedCtx.joined
				close(release)
				result := <-ensure
				require.True(t, result.Shared, "launch must join the ensure owner's native result")
				<-done
			} else {
				promoted, err = manager.Launch(ctx, req)
			}
			if source == "unbound" || source == "denied direct" || source == "blank shared" || source == "nul shared" {
				require.Error(t, err, "unbound slot must reject promotion before configuring the agent")
				require.Empty(t, observed.Load())
				require.Empty(t, execution.AgentCommand)
				require.Zero(t, receiver.received)
				require.Empty(t, receiver.stopInstanceCalls)
				retained, exists := manager.executionStore.GetBySessionID(execution.SessionID)
				require.True(t, exists, "failed preflight must retain the prepared terminal")
				require.Equal(t, execution.ID, retained.ID)
				return
			}
			require.NoError(t, err)
			_, err = manager.configureAndStartAgent(ctx, promoted)
			require.NoError(t, err)
			if source == "legacy unflagged" || source == "ordinary literal" {
				require.Equal(t, "x:synthetic-org-token", observed.Load(), "a helper without slot credentials keeps its base environment")
				require.Equal(t, execution.ID, promoted.ID)
				require.Zero(t, receiver.received)
				return
			}
			if source == "removed" {
				require.Equal(t, ":", observed.Load(), "native process must not inherit the terminal credential")
			} else {
				require.Equal(t, "x:"+expected, observed.Load(), "native child must receive the current input")
			}
			require.NotEqual(t, execution.ID, promoted.ID)
			require.Equal(t, 1, receiver.received)
			require.FileExists(t, filepath.Join(workspace, "preserved.txt"))
		})
	}
}
