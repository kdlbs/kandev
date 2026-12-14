package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	p "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type credentialMCPResolution struct {
	manager  *Manager
	secretID string
	err      error
}

func (r *credentialMCPResolution) Resolve(ctx context.Context, rc mcpconfig.ResolutionContext, _ mcpconfig.Policy) (*mcpconfig.EffectiveMCPResolution, error) {
	if r.err != nil {
		return nil, r.err
	}
	value, err := r.manager.ResolveMCPSecret(ctx, mcpconfig.MCPSecretRequest{SecretID: r.secretID, WorkspaceID: rc.WorkspaceID, TaskID: rc.TaskID, SessionID: rc.SessionID, AutomationRunID: rc.AutomationRunID, DefinitionID: "portal", InputName: "Authorization", ValidateOnly: rc.ValidateOnly})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", mcpconfig.ErrMCPSecretResolution, err)
	}
	return &mcpconfig.EffectiveMCPResolution{Servers: []mcpconfig.ResolvedServer{{Name: "portal", Type: mcpconfig.ServerTypeHTTP, URL: "https://portal.example.test", Headers: map[string]string{"Authorization": value}}}}, nil
}

func sharedMCPService(t *testing.T, manager *Manager) (*secrets.Service, string) {
	t.Helper()
	svc := secrets.NewService(secrets.NewUserVisibleStore(manager.secretStore), nil)
	svc.SetAuthEnabled(func() bool { return true })
	svc.SetSharedSecretAuthority(func(ctx context.Context, workspaceID, userID string) (authz.Decision, error) {
		if userID == "" {
			identity, _ := authn.IdentityFromContext(ctx)
			userID = identity.UserID
		}
		role := authz.WorkspaceRoleCollaborator
		if userID == "owner" {
			role = authz.WorkspaceRoleOwner
		}
		return authz.Decision{Role: role, Scopes: authz.WorkspaceScopes(role)}, nil
	})
	item, err := svc.Create(userContext("owner"), &secrets.CreateSecretRequest{Name: "PORTAL_KEY", Value: "synthetic-mcp-key", Scope: secrets.ScopeWorkspace, WorkspaceID: "workspace-1", OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyOwner})
	require.NoError(t, err)
	return svc, item.ID
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.3
func TestSharedMCPAuthorityIsSeparateFromRuntimeSecretRecovery(t *testing.T) {
	manager := newRuntimeSecretOwnerManager(t)
	owner, collaborator := userContext("owner"), userContext("collaborator")
	writer := &captureExecutorRunningWriter{}
	manager.SetExecutorRunningWriter(writer)
	instance := &ExecutorInstance{InstanceID: "runtime-mcp", AuthToken: "synthetic-runtime-token"}
	execution := &AgentExecution{ID: instance.InstanceID, TaskID: "task-1", SessionID: "session-1", RuntimeName: agentruntime.RuntimeSSH}
	_, err := manager.persistRuntimeSecrets(owner, instance, execution)
	require.NoError(t, err)
	require.NoError(t, manager.persistExecutorRunningResult(owner, execution))
	writer.prior = writer.running
	launch, err := manager.resolveLaunchRuntimeSecrets(collaborator, runtimeLaunchBinding{taskID: execution.TaskID, sessionID: execution.SessionID, previousID: execution.ID, executorType: string(models.ExecutorTypeSSH)}, map[string]interface{}{})
	require.NoError(t, err)
	require.Equal(t, "synthetic-runtime-token", launch.authToken)
	svc, secretID := sharedMCPService(t, manager)
	manager.SetSecretRuntimeResolver(svc)
	request := mcpconfig.MCPSecretRequest{SecretID: secretID, WorkspaceID: "workspace-1", TaskID: execution.TaskID, SessionID: execution.SessionID, DefinitionID: "portal", InputName: "Authorization"}
	value, err := manager.ResolveMCPSecret(collaborator, request)
	require.ErrorIs(t, err, secrets.ErrSharedSecretNotPermitted)
	require.Empty(t, value)
	value, err = manager.ResolveMCPSecret(owner, request)
	require.NoError(t, err)
	require.Equal(t, "synthetic-mcp-key", value)
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.5
func TestSharedMCPResetAndRestartRejectBeforeProcessEffects(t *testing.T) {
	for _, operation := range []string{"reset", "restart"} {
		t.Run(operation, func(t *testing.T) {
			manager := newTestManager(t)
			manager.workspaceInfoProvider = runtimeConfigResetWorkspaceInfo()
			mock := newRestartMockAgentctlServer(t, false, false)
			mock.modelState = runtimeConfigResetModelState()
			client := createTestClient(t, mock.server.URL)
			t.Cleanup(client.Close)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			t.Cleanup(cancel)
			require.NoError(t, client.StreamUpdates(ctx, func(_ agentctl.AgentEvent) {}, nil, nil))
			execution := runtimeConfigResetExecution(client, true)
			execution.WorkspaceID = "workspace-1"
			execution.SetModelState(&CachedModelState{CurrentModelID: "mock-smart"})
			require.NoError(t, manager.executionStore.Add(execution))
			resolution := &credentialMCPResolution{err: mcpconfig.ErrMCPSecretResolution}
			manager.SetMCPResolver(resolution)
			var err error
			if operation == "reset" {
				err = manager.ResetAgentContext(ctx, execution.ID)
			} else {
				err = manager.restartAgentProcess(ctx, execution.ID, nil)
			}
			require.ErrorIs(t, err, mcpconfig.ErrMCPSecretResolution)
			require.NotContains(t, mock.getHTTPActions(), "stop")
			require.NotContains(t, mock.getHTTPActions(), "configure")
			require.NotContains(t, mock.getWSActions(), "agent.session.reset")
			require.Equal(t, "mock-smart", execution.GetModelState().CurrentModelID)
			// Existing success histories cover reset/restart provider effects; this fixture must also reach them.
			manager.SetMCPResolver(&sessionMCPResolverFake{})
			if operation == "reset" {
				err = manager.ResetAgentContext(ctx, execution.ID)
			} else {
				err = manager.restartAgentProcess(ctx, execution.ID, nil)
			}
			require.NoError(t, err)
			if operation == "reset" {
				require.Contains(t, mock.getWSActions(), "agent.session.reset")
			} else {
				require.Contains(t, mock.getHTTPActions(), "stop")
			}
		})
	}
}

// @covers AC-WORKSPACES-SHARED-SECRETS-005.6
// @covers AC-WORKSPACES-SHARED-SECRETS-005.12
func TestSharedMCPPendingUpdateWaitsForNextAdmittedPrompt(t *testing.T) {
	manager := newTestManager(t)
	secretManager := newRuntimeSecretOwnerManager(t)
	svc, secretID := sharedMCPService(t, secretManager)
	manager.SetSecretRuntimeResolver(svc)
	manager.SetMCPResolver(&credentialMCPResolution{manager: manager, secretID: secretID})
	state := newSessionMCPStateFake()
	state.state["session-1"] = mcpconfig.SessionMCPSelectionState{DesiredRevision: 1, AppliedRevision: 0, ApplyState: mcpconfig.SessionMCPApplyStatePendingIdle}
	manager.SetMCPSelectionStateRepository(state)
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)
	mock.handler = func(message ws.Message) *ws.Message {
		if message.Action == "agent.initialize" {
			response, _ := ws.NewResponse(message.ID, message.Action, map[string]any{"success": true, "agent_info": map[string]any{"name": "test", "version": "1", "supports_session_load": true}})
			return response
		}
		return mock.defaultHandler(message)
	}
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	require.NoError(t, client.StreamUpdates(ctx, func(_ agentctl.AgentEvent) {}, nil, nil))
	_, err := client.Initialize(ctx, "kandev", "1")
	require.NoError(t, err)
	execution := newSessionMCPExecution(client)
	execution.promptDoneCh = make(chan PromptCompletionSignal, 1)
	require.NoError(t, manager.executionStore.Add(execution))
	background := context.WithValue(userContext("owner"), backgroundMCPContextKey{}, true)
	require.NoError(t, manager.applyPendingSessionMCP(background, execution.SessionID))
	current, err := state.GetMCPSelectionState(ctx, execution.SessionID)
	require.NoError(t, err)
	require.Equal(t, mcpconfig.SessionMCPApplyStateDeferredRestart, current.ApplyState)
	require.NotContains(t, mock.getActionLog(), "agent.session.load")
	_, err = manager.sessionManager.SendPrompt(authn.WithIdentity(ctx, authn.Identity{UserID: "collaborator"}), execution, "denied turn", true, nil, true)
	require.ErrorIs(t, err, mcpconfig.ErrMCPSecretResolution)
	require.NotContains(t, mock.getActionLog(), "agent.prompt")
	current, err = state.GetMCPSelectionState(ctx, execution.SessionID)
	require.NoError(t, err)
	require.Zero(t, current.AppliedRevision)
	_, err = manager.sessionManager.SendPrompt(authn.WithIdentity(ctx, authn.Identity{UserID: "owner"}), execution, "eligible turn", true, nil, true)
	require.NoError(t, err)
	actions := mock.getActionLog()
	require.Equal(t, []string{"agent.initialize", "agent.session.load", "agent.prompt"}, actions)
	current, err = state.GetMCPSelectionState(ctx, execution.SessionID)
	require.NoError(t, err)
	require.EqualValues(t, 1, current.AppliedRevision)
	uses, err := secretManager.secretStore.(secrets.SharedSecretStore).ListSharedSecretUses(ctx, secretID, "workspace-1", 10)
	require.NoError(t, err)
	require.Len(t, uses, 1)
	require.Equal(t, "owner", uses[0].ActorUserID)
}

type sharedMCPCreatingExecutor struct {
	*MockExecutor
	creates int
}

func (e *sharedMCPCreatingExecutor) CreateInstance(_ context.Context, request *ExecutorCreateRequest) (*ExecutorInstance, error) {
	e.creates++
	return &ExecutorInstance{InstanceID: request.InstanceID}, nil
}

func TestSharedMCPLaunchFailurePreventsRuntimeCreation(t *testing.T) {
	for _, failure := range []error{mcpconfig.ErrMCPSecretResolution, mcpconfig.ErrMCPEffectiveNameCollision, errors.New("catalog unavailable")} {
		t.Run(failure.Error(), func(t *testing.T) {
			manager := newTestManager(t)
			backend := &sharedMCPCreatingExecutor{MockExecutor: &MockExecutor{name: executor.NameStandalone}}
			manager.executorRegistry = NewExecutorRegistry(newTestLogger())
			manager.executorRegistry.Register(backend)
			manager.SetMCPResolver(&credentialMCPResolution{err: failure})
			request := &LaunchRequest{WorkspaceID: "workspace-1", TaskID: "task-1", SessionID: "session-1", Metadata: map[string]interface{}{}}
			agent := &testAgent{id: "test-agent", enabled: true}
			_, _, _, err := manager.launchBuildExecutorRequest(context.Background(), "execution-mcp", request, agent, nil, "", "", "", nil)
			require.ErrorIs(t, err, failure)
			require.Zero(t, backend.creates)
			manager.SetMCPResolver(&sessionMCPResolverFake{})
			_, _, _, err = manager.launchBuildExecutorRequest(context.Background(), "execution-mcp", request, agent, nil, "", "", "", nil)
			require.NoError(t, err)
			require.Equal(t, 1, backend.creates, "control must reach the actual runtime creation boundary")
		})
	}
}

type automationLaunchMCPResolver struct {
	manager  *Manager
	secretID string
}

func (r *automationLaunchMCPResolver) Resolve(ctx context.Context, rc mcpconfig.ResolutionContext, _ mcpconfig.Policy) (*mcpconfig.EffectiveMCPResolution, error) {
	if rc.Automation == nil || len(rc.Automation.DefinitionIDs) == 0 {
		return &mcpconfig.EffectiveMCPResolution{}, nil
	}
	value, err := r.manager.ResolveMCPSecret(ctx, mcpconfig.MCPSecretRequest{
		SecretID: r.secretID, WorkspaceID: rc.WorkspaceID, TaskID: rc.TaskID, SessionID: rc.SessionID,
		AutomationRunID: rc.AutomationRunID, DefinitionID: rc.Automation.DefinitionIDs[0], InputName: "Authorization", ValidateOnly: rc.ValidateOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", mcpconfig.ErrMCPSecretResolution, err)
	}
	return &mcpconfig.EffectiveMCPResolution{Servers: []mcpconfig.ResolvedServer{{
		Name: "automation-portal", DefinitionID: rc.Automation.DefinitionIDs[0], Type: mcpconfig.ServerTypeHTTP,
		URL: "https://portal.example.test", Headers: map[string]string{"Authorization": value},
	}}}, nil
}

func TestSharedMCPAutomationLaunchFailurePreventsRuntimeCreation(t *testing.T) {
	manager := newTestManager(t)
	secretManager := newRuntimeSecretOwnerManager(t)
	svc, secretID := sharedMCPService(t, secretManager)
	manager.SetSecretRuntimeResolver(svc)
	manager.SetMCPResolver(&automationLaunchMCPResolver{manager: manager, secretID: secretID})
	backend := &sharedMCPCreatingExecutor{MockExecutor: &MockExecutor{name: executor.NameStandalone}}
	manager.executorRegistry = NewExecutorRegistry(newTestLogger())
	manager.executorRegistry.Register(backend)
	request := &LaunchRequest{
		WorkspaceID: "workspace-1", TaskID: "task-1", SessionID: "session-1", Metadata: map[string]interface{}{},
		McpProfile: &p.Context{
			Surface: p.SurfaceAutomation,
			BuiltinPackages: &p.BuiltinManifest{
				Version: 2, CatalogVersion: 1, WorkspaceID: "workspace-1", TaskID: "task-1", Surface: p.SurfaceAutomation,
				AutomationID: "automation-1", AutomationRevision: 1, AutomationDefinitionIDs: []string{"automation-mcp"},
				Packages: []p.PackageID{p.PackageCore}, Origins: map[p.PackageID]string{p.PackageCore: "required"},
			},
		},
	}
	agent := &testAgent{id: "test-agent", enabled: true}
	_, _, _, err := manager.launchBuildExecutorRequest(userContext("collaborator"), "execution-auto-mcp", request, agent, nil, "", "", "", nil)
	require.ErrorIs(t, err, mcpconfig.ErrMCPSecretResolution)
	require.Zero(t, backend.creates)

	execReq, _, _, err := manager.launchBuildExecutorRequest(userContext("owner"), "execution-auto-mcp", request, agent, nil, "", "", "", nil)
	require.NoError(t, err)
	require.Equal(t, 1, backend.creates)
	require.Len(t, execReq.McpServers, 1)
	require.Equal(t, "automation-portal", execReq.McpServers[0].Name)
	require.Equal(t, "synthetic-mcp-key", execReq.McpServers[0].Headers["Authorization"])
}

func TestSharedMCPPublicRecoveryRestoresExecutorActor(t *testing.T) {
	for _, operation := range []string{"reset", "restart"} {
		t.Run(operation, func(t *testing.T) {
			manager := newTestManager(t)
			manager.workspaceInfoProvider = runtimeConfigResetWorkspaceInfo()
			mock := newRestartMockAgentctlServer(t, false, false)
			mock.modelState = runtimeConfigResetModelState()
			client := createTestClient(t, mock.server.URL)
			t.Cleanup(client.Close)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			t.Cleanup(cancel)
			require.NoError(t, client.StreamUpdates(ctx, func(_ agentctl.AgentEvent) {}, nil, nil))
			execution := runtimeConfigResetExecution(client, true)
			execution.WorkspaceID = "workspace-1"
			execution.SetModelState(&CachedModelState{CurrentModelID: "mock-smart"})
			require.NoError(t, manager.executionStore.Add(execution))
			secretManager := newRuntimeSecretOwnerManager(t)
			service, secretID := sharedMCPService(t, secretManager)
			manager.SetSecretRuntimeResolver(service)
			manager.SetMCPResolver(&credentialMCPResolution{manager: manager, secretID: secretID})
			admissions := installSharedMCPPersistedActorAdmission(t, manager, execution)
			recoverAgent := manager.ResetAgentContext
			if operation == "restart" {
				recoverAgent = manager.RestartAgentProcess
			}
			err := recoverAgent(ctx, execution.ID)
			require.ErrorIs(t, err, secrets.ErrSharedSecretNotPermitted)
			require.NotErrorIs(t, err, secrets.ErrSecretActorRequired)
			require.Equal(t, 1, *admissions)
			require.NotContains(t, mock.getHTTPActions(), "stop")
			require.NotContains(t, mock.getHTTPActions(), "configure")
			require.NotContains(t, mock.getWSActions(), "agent.session.reset")
			policy := secrets.UsePolicyCollaborators
			_, err = service.UpdateWorkspaceSecret(userContext("owner"), secretID, execution.WorkspaceID, &secrets.UpdateSecretRequest{UsePolicy: &policy})
			require.NoError(t, err)
			require.NoError(t, recoverAgent(ctx, execution.ID))
			require.Equal(t, 2, *admissions)
			if operation == "reset" {
				require.Contains(t, mock.getWSActions(), "agent.session.reset")
			} else {
				require.Contains(t, mock.getHTTPActions(), "stop")
			}
			uses, err := secretManager.secretStore.(secrets.SharedSecretStore).ListSharedSecretUses(ctx, secretID, execution.WorkspaceID, 10)
			require.NoError(t, err)
			require.NotEmpty(t, uses)
			for _, use := range uses {
				require.Equal(t, "collaborator", use.ActorUserID)
			}
			// A real interactive caller remains authoritative over the persisted actor.
			require.NoError(t, recoverAgent(authn.WithIdentity(ctx, authn.Identity{UserID: "owner"}), execution.ID))
			require.Equal(t, 3, *admissions)
			uses, err = secretManager.secretStore.(secrets.SharedSecretStore).ListSharedSecretUses(ctx, secretID, execution.WorkspaceID, 10)
			require.NoError(t, err)
			require.Equal(t, "owner", uses[0].ActorUserID)
		})
	}
}

func installSharedMCPPersistedActorAdmission(t *testing.T, manager *Manager, execution *AgentExecution) *int {
	t.Helper()
	repo := newSettingsSourceRecoveryRepository(t, execution.TaskID, "seed-session")
	require.NoError(t, repo.CreateTaskSession(userContext("collaborator"), &models.TaskSession{
		ID: execution.SessionID, TaskID: execution.TaskID, State: models.TaskSessionStateWaitingForInput,
	}))
	admissions := 0
	manager.SetExecutorAdmission(func(ctx context.Context, sessionID, _, _ string) (context.Context, error) {
		admissions++
		require.Equal(t, execution.SessionID, sessionID)
		if _, present := authn.IdentityFromContext(ctx); present {
			return ctx, nil
		}
		session, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			return ctx, err
		}
		require.Equal(t, "collaborator", session.ExecutorActorUserID)
		return authn.WithIdentity(ctx, authn.Identity{UserID: session.ExecutorActorUserID}), nil
	})
	return &admissions
}
