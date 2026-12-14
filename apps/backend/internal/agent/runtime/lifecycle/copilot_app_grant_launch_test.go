package lifecycle

import (
	"context"
	"errors"
	"testing"

	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

type recordingCopilotGrantResolver struct {
	calls  int
	req    CopilotAppGrantRequest
	token  CopilotAppGrantToken
	err    error
	during func()
}

func (r *recordingCopilotGrantResolver) ResolveCopilotAppGrant(
	_ context.Context,
	req CopilotAppGrantRequest,
) (CopilotAppGrantToken, error) {
	r.calls++
	r.req = req
	if r.during != nil {
		r.during()
	}
	return r.token, r.err
}

func copilotGrantProfile(profileEnv ...settingsmodels.ProfileEnvVar) *AgentProfileInfo {
	return &AgentProfileInfo{
		ProfileID: "profile-copilot", AgentName: agents.CopilotACPAgentID, EnvVars: profileEnv,
	}
}

func TestSelectCopilotAppGrantHonorsModeAndSource(t *testing.T) {
	profile := copilotGrantProfile(settingsmodels.ProfileEnvVar{
		Key: CopilotAppGrantEnvKey, Value: "cpg_selector",
	})
	req := &LaunchRequest{ExecutorType: "ssh"}
	selector, err := selectCopilotAppGrant(req, agents.NewCopilotACP(), profile, req.ExecutorProfileConfig)
	if err != nil || selector != "cpg_selector" {
		t.Fatalf("managed selection = %q, %v", selector, err)
	}
	req.ExecutorProfileConfig = map[string]string{authmode.ConfigKey: string(authmode.Executor)}
	selector, err = selectCopilotAppGrant(req, agents.NewCopilotACP(), profile, req.ExecutorProfileConfig)
	if err != nil || selector != "" {
		t.Fatalf("executor selection = %q, %v; want none", selector, err)
	}

	secretProfile := copilotGrantProfile(settingsmodels.ProfileEnvVar{
		Key: CopilotAppGrantEnvKey, SecretID: "secret-1",
	})
	req.ExecutorProfileConfig = nil
	if _, err := selectCopilotAppGrant(req, agents.NewCopilotACP(), secretProfile, req.ExecutorProfileConfig); err == nil {
		t.Fatal("managed secret-backed selector was accepted")
	}
	req.ExecutorProfileConfig = map[string]string{authmode.ConfigKey: string(authmode.Executor)}
	if _, err := selectCopilotAppGrant(req, agents.NewCopilotACP(), secretProfile, req.ExecutorProfileConfig); err != nil {
		t.Fatalf("executor mode validated a stripped selector: %v", err)
	}

	req.ExecutorProfileConfig = nil
	if _, err := selectCopilotAppGrant(req, agents.NewClaudeACP(), profile, req.ExecutorProfileConfig); err == nil {
		t.Fatal("a non-Copilot profile accepted a Copilot App grant selection")
	}
}

func TestCopilotAppGrantSelectorIsManagedIntentOnSSH(t *testing.T) {
	manager := &Manager{}
	req := &LaunchRequest{ExecutorType: "ssh"}
	profile := copilotGrantProfile(settingsmodels.ProfileEnvVar{
		Key: CopilotAppGrantEnvKey, Value: "cpg_selector",
	})
	if err := manager.resolveAgentAuthMode(req, agents.NewCopilotACP(), profile); err != nil {
		t.Fatal(err)
	}
	if req.AgentAuthMode != authmode.Managed || req.CopilotAppGrantID != "cpg_selector" {
		t.Fatalf("mode=%s selector=%q", req.AgentAuthMode, req.CopilotAppGrantID)
	}
}

func TestProfileWithoutCopilotSelectorRemovesSecretReference(t *testing.T) {
	profile := copilotGrantProfile(
		settingsmodels.ProfileEnvVar{Key: "PATH", Value: "/usr/bin"},
		settingsmodels.ProfileEnvVar{Key: CopilotAppGrantEnvKey, SecretID: "secret-1"},
	)
	filtered := profileWithoutCopilotSelector(profile)
	if len(filtered.EnvVars) != 1 || filtered.EnvVars[0].Key != "PATH" {
		t.Fatalf("filtered env = %+v", filtered.EnvVars)
	}
	if len(profile.EnvVars) != 2 {
		t.Fatal("source profile was mutated")
	}
}

func TestResolveCopilotAppGrantUsesCapturedActorAndExecution(t *testing.T) {
	recorder := &recordingCopilotGrantResolver{token: CopilotAppGrantToken{AccessToken: "ghu_token", Revision: 2}}
	manager := &Manager{copilotAppGrants: recorder}
	execution := &AgentExecution{
		ID: "execution-1", TaskID: "task-1", SessionID: "session-1", WorkspaceID: "ws-1",
		LaunchActorUserID: "user-1", CopilotAppGrantID: "cpg_selector",
	}
	token, revision, err := manager.resolveCopilotAppGrantToken(context.Background(), execution)
	if err != nil || token != "ghu_token" || revision != 2 || recorder.calls != 1 {
		t.Fatalf("resolve = %q, %d, %v, calls=%d", token, revision, err, recorder.calls)
	}
	if recorder.req.ActorUserID != "user-1" || recorder.req.WorkspaceID != "ws-1" ||
		recorder.req.ExecutionID != "execution-1" || recorder.req.TaskID != "task-1" ||
		recorder.req.SessionID != "session-1" {
		t.Fatalf("request = %+v", recorder.req)
	}

	execution.LaunchActorUserID = ""
	if _, _, err := manager.resolveCopilotAppGrantToken(context.Background(), execution); err == nil {
		t.Fatal("background launch without an actor resolved a grant")
	}
}

func TestCopilotGrantLaunchCurrentRejectsSupersededAttempt(t *testing.T) {
	store := NewExecutionStore()
	execution := &AgentExecution{ID: "execution-1", SessionID: "session-1", CopilotAppGrantID: "cpg_selector"}
	if err := store.Add(execution); err != nil {
		t.Fatal(err)
	}
	manager := &Manager{executionStore: store}
	if !manager.copilotGrantLaunchCurrent(execution, 0) {
		t.Fatal("current launch was rejected")
	}
	execution.startupAttemptGeneration = 2
	if manager.copilotGrantLaunchCurrent(execution, 0) {
		t.Fatal("superseded launch attempt was accepted")
	}
	store.Remove(execution.ID)
	if manager.copilotGrantLaunchCurrent(execution, 2) {
		t.Fatal("stopped execution was accepted")
	}
}

func TestRejectCopilotAppGrantIgnoresUnboundExecution(t *testing.T) {
	store := NewExecutionStore()
	execution := &AgentExecution{ID: "execution-1", SessionID: "session-1", LaunchActorUserID: "user-1"}
	if err := store.Add(execution); err != nil {
		t.Fatal(err)
	}
	manager := &Manager{executionStore: store}
	rejector := &recordingCopilotRejector{}
	manager.copilotAppGrants = rejector
	if err := manager.RejectCopilotAppGrant(context.Background(), execution.ID); err != nil {
		t.Fatal(err)
	}
	if rejector.calls != 0 {
		t.Fatalf("unbound execution produced %d rejections", rejector.calls)
	}
}

type recordingCopilotRejector struct {
	calls int
	req   CopilotAppGrantRequest
}

func (r *recordingCopilotRejector) ResolveCopilotAppGrant(
	context.Context,
	CopilotAppGrantRequest,
) (CopilotAppGrantToken, error) {
	return CopilotAppGrantToken{}, errors.New("unexpected resolve")
}

func (r *recordingCopilotRejector) RejectCopilotAppGrant(
	_ context.Context,
	req CopilotAppGrantRequest,
) error {
	r.calls++
	r.req = req
	return nil
}

func TestCopilotSelectorSecretIsNeverRevealedOrInjected(t *testing.T) {
	manager := newTestManager(t)
	manager.secretStore = &inMemorySecretStore{
		store: map[string]*secrets.SecretWithValue{}, revealErr: errors.New("secret should not be read"),
	}
	env, err := manager.resolveAgentProfileEnvVarsWithPartial(context.Background(), []settingsmodels.ProfileEnvVar{
		{Key: CopilotAppGrantEnvKey, SecretID: "secret-1"},
		{Key: "PATH", Value: "/usr/bin"},
	}, false)
	if err != nil {
		t.Fatalf("resolve profile env: %v", err)
	}
	if _, ok := env[CopilotAppGrantEnvKey]; ok {
		t.Fatal("selector entered generic profile environment")
	}
	if env["PATH"] != "/usr/bin" {
		t.Fatal("unrelated profile environment was lost")
	}
	if env := envWithoutCopilotSelector(map[string]string{CopilotAppGrantEnvKey: "cpg_x", "PATH": "/x"}); len(env) != 1 {
		t.Fatalf("filtered env = %v", env)
	}
	if definitions := filterCopilotSelectorDefinitions([]runtimeenv.Definition{
		{Key: CopilotAppGrantEnvKey, Literal: "cpg_x"}, {Key: "PATH", Literal: "/x"},
	}); len(definitions) != 1 {
		t.Fatalf("filtered definitions = %v", definitions)
	}
}

func TestCopilotSelectorIsRemovedFromLaunchMetadata(t *testing.T) {
	metadata := map[string]interface{}{
		CopilotAppGrantEnvKey: "cpg_top",
		runtimeEnvOverlayMetadataKey: map[string]string{
			CopilotAppGrantEnvKey: "cpg_nested",
			"PATH":                "/usr/bin",
		},
	}
	stripCopilotSelectorFromMetadata(metadata)
	if _, ok := metadata[CopilotAppGrantEnvKey]; ok {
		t.Fatal("top-level selector remained in launch metadata")
	}
	env := metadata[runtimeEnvOverlayMetadataKey].(map[string]string)
	if _, ok := env[CopilotAppGrantEnvKey]; ok {
		t.Fatal("nested selector remained in launch metadata")
	}
	if env["PATH"] != "/usr/bin" {
		t.Fatal("unrelated metadata env was removed")
	}
}

func TestRecoveredExecutorModePrecedesGrantSelection(t *testing.T) {
	manager := &Manager{}
	req := &LaunchRequest{
		ExecutorType: "ssh",
		Metadata: map[string]interface{}{
			MetadataKeyAgentAuthMode: string(authmode.Executor),
		},
	}
	profile := copilotGrantProfile(settingsmodels.ProfileEnvVar{
		Key: CopilotAppGrantEnvKey, Value: "cpg_selector",
	})
	if err := manager.resolveAgentAuthMode(req, agents.NewCopilotACP(), profile); err != nil {
		t.Fatal(err)
	}
	if req.AgentAuthMode != authmode.Executor || req.CopilotAppGrantID != "" {
		t.Fatalf("mode=%s selector=%q", req.AgentAuthMode, req.CopilotAppGrantID)
	}
}
