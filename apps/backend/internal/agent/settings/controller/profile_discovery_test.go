package controller

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/copilotplugins"
	"github.com/kandev/kandev/internal/agent/hostcli"
	"github.com/kandev/kandev/internal/agent/hostutility"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/secrets"
)

type recordingProfileDiscoveryUtility struct {
	request           hostutility.ProfileCapabilityRequest
	called            bool
	runtimeInfo       *agents.RuntimeInfo
	capabilityResult  *hostutility.ProfileCapabilityResult
	modelResolution   hostutility.ModelConfigResolution
	agentCapabilities hostutility.AgentCapabilities
	refreshCalled     chan struct{}
}

func (f *recordingProfileDiscoveryUtility) Get(string) (hostutility.AgentCapabilities, bool) {
	if f.agentCapabilities.Status != "" {
		return f.agentCapabilities, true
	}
	return hostutility.AgentCapabilities{Status: hostutility.StatusOK}, true
}

func (f *recordingProfileDiscoveryUtility) Refresh(context.Context, string) (hostutility.AgentCapabilities, error) {
	if f.refreshCalled != nil {
		select {
		case f.refreshCalled <- struct{}{}:
		default:
		}
	}
	return hostutility.AgentCapabilities{Status: hostutility.StatusOK}, nil
}

func (f *recordingProfileDiscoveryUtility) ResolveModelConfig(
	context.Context,
	string,
	hostutility.ModelConfigResolutionRequest,
) (hostutility.ModelConfigResolution, error) {
	if f.modelResolution.Status != "" {
		return f.modelResolution, nil
	}
	return hostutility.ModelConfigResolution{Status: hostutility.StatusOK}, nil
}

func (f *recordingProfileDiscoveryUtility) ProbeProfileCapabilities(
	_ context.Context,
	_ string,
	request hostutility.ProfileCapabilityRequest,
) (hostutility.ProfileCapabilityResult, error) {
	f.called = true
	f.request = request
	if f.capabilityResult != nil {
		return *f.capabilityResult, nil
	}
	return hostutility.ProfileCapabilityResult{
		ContextRevision: "revision-1",
		Capabilities: hostutility.AgentCapabilities{
			Status:         hostutility.StatusOK,
			RuntimeInfo:    f.runtimeInfo,
			CurrentModelID: "model-a",
			CurrentModeID:  "build",
			Models:         []hostutility.Model{{ID: "model-a", Name: "Model A"}},
			Modes:          []hostutility.Mode{{ID: "build", Name: "Build"}},
			Commands:       []hostutility.Command{{Name: "init", Description: "Initialize"}},
		},
	}, nil
}

func TestCopilotFusionDiscovery(t *testing.T) {
	ctrl, _, id := newCopilotDiscoveryController(t)
	ctrl.hostUtility = &recordingProfileDiscoveryUtility{capabilityResult: &hostutility.ProfileCapabilityResult{
		Capabilities:       hostutility.AgentCapabilities{Status: hostutility.StatusOK, Models: []hostutility.Model{{ID: "auto"}}},
		CopilotFusionTiers: []string{"future-tier"},
	}}
	resp, err := ctrl.FetchProfileDynamicModels(t.Context(), agents.CopilotACPAgentID, dto.ProfileCapabilityRequest{
		ProfileID: id, Refresh: true, AuthorizationScope: "user-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resp.CopilotFusionTiers, []string{"future-tier"}) || len(resp.Models) != 1 || resp.Models[0].ID != "auto" {
		t.Fatalf("expected tiers separate from the model list: %+v", resp)
	}
}

func TestCopilotPluginProfileProbeFailureReason(t *testing.T) {
	tests := []struct {
		name         string
		agentName    string
		status       hostutility.Status
		reasonCode   string
		selectPlugin bool
		wantReason   bool
	}{
		{
			name:         "policy-unverified Copilot profile",
			agentName:    agents.CopilotACPAgentID,
			status:       hostutility.StatusUnsupported,
			reasonCode:   string(copilotplugins.ReasonPolicyUnverified),
			selectPlugin: true,
			wantReason:   true,
		},
		{
			name:         "missing reason",
			agentName:    agents.CopilotACPAgentID,
			status:       hostutility.StatusUnsupported,
			selectPlugin: true,
		},
		{
			name:         "unknown reason",
			agentName:    agents.CopilotACPAgentID,
			status:       hostutility.StatusUnsupported,
			reasonCode:   "native_output",
			selectPlugin: true,
		},
		{
			name:         "successful response",
			agentName:    agents.CopilotACPAgentID,
			status:       hostutility.StatusOK,
			reasonCode:   string(copilotplugins.ReasonPolicyUnverified),
			selectPlugin: true,
		},
		{
			name:         "authentication failure",
			agentName:    agents.CopilotACPAgentID,
			status:       hostutility.StatusAuthRequired,
			reasonCode:   string(copilotplugins.ReasonPolicyUnverified),
			selectPlugin: true,
		},
		{
			name:       "foreign provider",
			agentName:  "codex-acp",
			status:     hostutility.StatusUnsupported,
			reasonCode: string(copilotplugins.ReasonPolicyUnverified),
		},
		{
			name:       "empty plugin selection",
			agentName:  agents.CopilotACPAgentID,
			status:     hostutility.StatusUnsupported,
			reasonCode: string(copilotplugins.ReasonPolicyUnverified),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl, repo, ctx, codexID, _ := newProviderTestController(t)
			agentID := codexID
			if tt.agentName == agents.CopilotACPAgentID {
				copilot := &models.Agent{Name: agents.CopilotACPAgentID}
				if err := repo.CreateAgent(ctx, copilot); err != nil {
					t.Fatalf("seed Copilot agent: %v", err)
				}
				agentID = copilot.ID
			}
			var selectedPlugins []string
			if tt.selectPlugin {
				selectedPlugins = []string{"installed:m/spark"}
			}
			profile := &models.AgentProfile{
				AgentID: agentID, Name: "Profile", Model: "model-a",
				CopilotSelectedPlugins: selectedPlugins,
			}
			if err := repo.CreateAgentProfile(ctx, profile); err != nil {
				t.Fatalf("seed profile: %v", err)
			}

			utility := &recordingProfileDiscoveryUtility{
				capabilityResult: &hostutility.ProfileCapabilityResult{
					ContextRevision: "revision-1",
					ReasonCode:      tt.reasonCode,
					Capabilities: hostutility.AgentCapabilities{
						Status: tt.status,
						Error:  "provider output includes TOKEN=secret-value at /private/native/path",
					},
				},
				modelResolution: hostutility.ModelConfigResolution{
					Status:          tt.status,
					Error:           "provider output includes TOKEN=secret-value at /private/native/path",
					ContextRevision: "revision-2",
					ReasonCode:      tt.reasonCode,
				},
				agentCapabilities: hostutility.AgentCapabilities{
					Status: hostutility.StatusUnsupported,
					Error:  "agent-wide agent failure",
				},
			}
			ctrl.hostUtility = utility

			capability, err := ctrl.FetchProfileDynamicModels(ctx, tt.agentName, dto.ProfileCapabilityRequest{
				ProfileID: profile.ID, AuthorizationScope: "user-1",
			})
			if err != nil {
				t.Fatalf("FetchProfileDynamicModels: %v", err)
			}
			if capability.Status != string(tt.status) {
				t.Fatalf("capability status = %q, want %q", capability.Status, tt.status)
			}
			if capability.Error == nil || *capability.Error != profileFailureMessage(tt.status) ||
				strings.Contains(*capability.Error, "secret-value") || strings.Contains(*capability.Error, "/private/native/path") {
				t.Fatalf("capability error = %v, want sanitized status message", capability.Error)
			}
			requireProfileReasonCode(t, capability, tt.wantReason)

			modelOptions, err := ctrl.ResolveAgentModelConfig(ctx, tt.agentName, dto.ResolveAgentModelConfigRequest{
				Model: "model-a", ProfileID: profile.ID, AuthorizationScope: "user-1",
			})
			if err != nil {
				t.Fatalf("ResolveAgentModelConfig: %v", err)
			}
			if modelOptions.Status != string(tt.status) {
				t.Fatalf("model option status = %q, want %q", modelOptions.Status, tt.status)
			}
			wantModelError := "model option resolution failed"
			if tt.status == hostutility.StatusAuthRequired {
				wantModelError = agentAuthenticationRequiredMessage
			}
			if modelOptions.Error == nil || *modelOptions.Error != wantModelError ||
				strings.Contains(*modelOptions.Error, "secret-value") || strings.Contains(*modelOptions.Error, "/private/native/path") {
				t.Fatalf("model option error = %v, want %q", modelOptions.Error, wantModelError)
			}
			requireProfileReasonCode(t, modelOptions, tt.wantReason)

			if tt.name == "policy-unverified Copilot profile" {
				agentWide, err := ctrl.FetchDynamicModels(ctx, tt.agentName, false)
				if err != nil {
					t.Fatalf("FetchDynamicModels: %v", err)
				}
				requireProfileReasonCode(t, agentWide, false)
				if agentWide.Status != string(hostutility.StatusUnsupported) ||
					agentWide.Error == nil || *agentWide.Error != "agent-wide agent failure" {
					t.Fatalf("agent-wide discovery changed its existing projection: %#v", agentWide)
				}
			}
		})
	}
}

func TestAntigravitySettingsRejectsCapabilitiesFromPreviousRuntime(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX CLI script")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("KANDEV_HOME_DIR", t.TempDir())
	binDir := t.TempDir()
	cliPath := filepath.Join(binDir, "agy")
	writeAntigravityCLI(t, cliPath, "1.5.15")
	t.Setenv("PATH", binDir)

	controller, _, ctx, _, _ := newProviderTestController(t)
	stale := hostutility.AgentCapabilities{
		RuntimeVariant: "standalone",
		Status:         hostutility.StatusOK,
		Models:         []hostutility.Model{{ID: "standalone-only", Name: "Standalone only"}},
	}
	utility := &recordingProfileDiscoveryUtility{
		agentCapabilities: stale,
		capabilityResult:  &hostutility.ProfileCapabilityResult{Capabilities: stale},
		refreshCalled:     make(chan struct{}, 2),
	}
	controller.hostUtility = utility
	envVars := []dto.ProfileEnvVarDTO{}
	cliFlags := []dto.CLIFlagDTO{}
	commandPrefix := ""
	response, err := controller.FetchProfileDynamicModels(ctx, agents.AntigravityACPAgentID, dto.ProfileCapabilityRequest{
		AuthorizationScope: "user-antigravity",
		LaunchSettings: &dto.ProfileLaunchSettingsRequest{
			EnvVars: &envVars, CLIFlags: &cliFlags, CommandPrefix: &commandPrefix,
		},
	})
	if err != nil {
		t.Fatalf("FetchProfileDynamicModels: %v", err)
	}
	if response.RuntimeVariant != "cli" || response.Status != string(hostutility.StatusProbing) || len(response.Models) != 0 {
		t.Fatalf("profile snapshot = variant %q, status %q, models %+v; want cli/probing/empty", response.RuntimeVariant, response.Status, response.Models)
	}

	modelConfig := controller.buildModelConfigFromHostUtility(ctx, agents.AntigravityACPAgentID)
	if modelConfig.RuntimeVariant != "cli" || modelConfig.Status != string(hostutility.StatusProbing) || len(modelConfig.AvailableModels) != 0 {
		t.Fatalf("agent snapshot = variant %q, status %q, models %+v; want cli/probing/empty", modelConfig.RuntimeVariant, modelConfig.Status, modelConfig.AvailableModels)
	}

	dynamic, err := controller.FetchDynamicModels(ctx, agents.AntigravityACPAgentID, false)
	if err != nil || dynamic.Status != string(hostutility.StatusProbing) {
		t.Fatalf("dynamic snapshot = %#v, error = %v; want probing while CLI refresh starts", dynamic, err)
	}
	select {
	case <-utility.refreshCalled:
	case <-time.After(time.Second):
		t.Fatal("runtime change did not start a replacement capability probe")
	}
	if _, err := controller.FetchDynamicModels(ctx, agents.AntigravityACPAgentID, false); err != nil {
		t.Fatalf("FetchDynamicModels on repeated poll: %v", err)
	}
	select {
	case <-utility.refreshCalled:
		t.Fatal("repeated settings poll started another probe for the same runtime")
	case <-time.After(50 * time.Millisecond):
	}
}

func requireProfileReasonCode(t *testing.T, response any, want bool) {
	t.Helper()
	payload, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	raw, present := fields["reason_code"]
	if present != want {
		t.Fatalf("reason_code presence = %t, want %t in %s", present, want, payload)
	}
	if !present {
		return
	}
	var got string
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode reason_code: %v", err)
	}
	if got != string(copilotplugins.ReasonPolicyUnverified) {
		t.Fatalf("reason_code = %q, want policy_unverified", got)
	}
}

// @covers AC-AGENTS-RUNTIME-UPDATES-004.1
func TestFetchProfileDynamicModelsPreservesRuntimeInfo(t *testing.T) {
	ctrl, _, ctx, _, _ := newProviderTestController(t)
	utility := &recordingProfileDiscoveryUtility{
		runtimeInfo: &agents.RuntimeInfo{
			Scope: "host",
			Components: []agents.RuntimeComponent{{
				Role: agents.RuntimeComponentBridge, Name: "Codex", ObservedVersion: "1.11.0",
			}},
		},
	}
	ctrl.hostUtility = utility
	ctrl.hostCLIModels = map[string]hostCLIModelEntry{"codex-acp": {
		status: hostCLIModelStatusOK, checkedAt: time.Now(),
		models: []hostcli.Model{{ID: "cli-only", Name: "CLI Only"}},
	}}
	envVars := []dto.ProfileEnvVarDTO{}
	cliFlags := []dto.CLIFlagDTO{}
	commandPrefix := ""

	response, err := ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{
		AuthorizationScope: "user-runtime-info",
		LaunchSettings: &dto.ProfileLaunchSettingsRequest{
			EnvVars:       &envVars,
			CLIFlags:      &cliFlags,
			CommandPrefix: &commandPrefix,
		},
	})
	if err != nil {
		t.Fatalf("FetchProfileDynamicModels: %v", err)
	}

	if response.ContextRevision != "revision-1" || response.Discovery == nil || response.Discovery.Status != hostCLIModelStatusOK {
		t.Fatalf("profile discovery metadata = %+v", response)
	}
	if len(response.Models) != 2 || response.Models[0].ID != "cli-only" || response.Models[1].ID != "model-a" {
		t.Fatalf("merged profile models = %+v", response.Models)
	}
	payload, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var runtimeInfo struct {
		Scope      string `json:"scope"`
		Components []struct {
			Role            string `json:"role"`
			ObservedVersion string `json:"observed_version"`
		} `json:"components"`
	}
	if err := json.Unmarshal(fields["runtime_info"], &runtimeInfo); err != nil {
		t.Fatalf("decode runtime_info: %v", err)
	}
	if runtimeInfo.Scope != "host" || len(runtimeInfo.Components) == 0 ||
		runtimeInfo.Components[0].Role != "bridge" || runtimeInfo.Components[0].ObservedVersion != "1.11.0" {
		t.Fatalf("runtime_info = %s, want host bridge observation 1.11.0", fields["runtime_info"])
	}
}

func TestFetchProfileDynamicModelsUsesSavedLaunchSettings(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	profile := &models.AgentProfile{
		AgentID:       agentID,
		Name:          "Profile",
		Model:         "model-a",
		EnvVars:       []models.ProfileEnvVar{{Key: "CODEX_PATH", Value: "/profile/codex"}},
		CLIFlags:      []models.CLIFlag{{Flag: "--profile-catalog=saved", Enabled: true}},
		CommandPrefix: "npx --",
	}
	if err := repo.CreateAgentProfile(ctx, profile); err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	utility := &recordingProfileDiscoveryUtility{}
	ctrl.hostUtility = utility

	response, err := ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{
		ProfileID: profile.ID, AuthorizationScope: "user-1", Refresh: true,
	})
	if err != nil {
		t.Fatalf("FetchProfileDynamicModels: %v", err)
	}
	if utility.request.Refresh != true {
		t.Fatal("profile refresh flag was not forwarded")
	}
	want := hostutility.ProfileProbeContext{
		ReuseScope:    "user-1",
		Scope:         "user-1:" + profile.ID,
		Env:           map[string]string{"CODEX_PATH": "/profile/codex"},
		CLIFlags:      []string{"--profile-catalog=saved"},
		CommandPrefix: []string{"npx", "--"},
	}
	if !reflect.DeepEqual(utility.request.Context, want) {
		t.Fatalf("resolved profile context = %#v, want %#v", utility.request.Context, want)
	}
	if response.Status != string(hostutility.StatusOK) || response.ContextRevision != "revision-1" {
		t.Fatalf("response status/revision = %q/%q", response.Status, response.ContextRevision)
	}
	if len(response.Models) != 1 || response.Models[0].ID != "model-a" || response.Models[0].Name != "Model A" ||
		len(response.Modes) != 1 || response.Modes[0].ID != "build" ||
		len(response.Commands) != 1 || response.Commands[0].Name != "init" {
		t.Fatalf("profile capability response omitted provider data: %#v", response)
	}
}

func TestFetchProfileDynamicModelsMapsSavedLoginOverride(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	profile := &models.AgentProfile{AgentID: agentID, Name: "Profile", Model: "model-a"}
	if err := repo.CreateAgentProfile(ctx, profile); err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	ctrl.hostUtility = &recordingProfileDiscoveryUtility{capabilityResult: &hostutility.ProfileCapabilityResult{
		ContextRevision:  "revision-saved-login",
		OverriddenEnvKey: "OPENCODE_API_KEY",
		Capabilities: hostutility.AgentCapabilities{
			Status:         hostutility.StatusOK,
			CurrentModelID: "model-a",
			Models:         []hostutility.Model{{ID: "model-a", Name: "Model A"}},
		},
	}}

	response, err := ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{
		ProfileID: profile.ID, AuthorizationScope: "user-1",
	})
	if err != nil {
		t.Fatalf("FetchProfileDynamicModels: %v", err)
	}
	if response.OverriddenEnvKey != "OPENCODE_API_KEY" {
		t.Fatalf("overridden environment key = %q, want OPENCODE_API_KEY", response.OverriddenEnvKey)
	}
}

func TestFetchProfileDynamicModelsUsesCompleteDraftSnapshot(t *testing.T) {
	ctrl, _, ctx, _, _ := newProviderTestController(t)
	utility := &recordingProfileDiscoveryUtility{}
	ctrl.hostUtility = utility
	envVars := []dto.ProfileEnvVarDTO{{Key: "CODEX_PATH", Value: "/draft/codex"}}
	cliFlags := []dto.CLIFlagDTO{{Flag: "--profile-catalog=draft", Enabled: true}}
	commandPrefix := "sandbox --"

	_, err := ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{
		AuthorizationScope: "user-2",
		LaunchSettings: &dto.ProfileLaunchSettingsRequest{
			EnvVars:       &envVars,
			CLIFlags:      &cliFlags,
			CommandPrefix: &commandPrefix,
		},
	})
	if err != nil {
		t.Fatalf("FetchProfileDynamicModels draft: %v", err)
	}
	want := hostutility.ProfileProbeContext{
		ReuseScope:    "user-2",
		Scope:         "user-2:draft:codex-acp",
		Env:           map[string]string{"CODEX_PATH": "/draft/codex"},
		CLIFlags:      []string{"--profile-catalog=draft"},
		CommandPrefix: []string{"sandbox", "--"},
	}
	if !reflect.DeepEqual(utility.request.Context, want) {
		t.Fatalf("resolved draft context = %#v, want %#v", utility.request.Context, want)
	}
}

func TestFetchProfileDynamicModelsRejectsUnavailableSecretsBeforeProbe(t *testing.T) {
	cases := []struct {
		name        string
		secretStore *profileSecretStore
	}{
		{name: "deleted global secret", secretStore: &profileSecretStore{}},
		{
			name: "workspace secret",
			secretStore: &profileSecretStore{secret: &secrets.Secret{
				ID: "secret-1", Scope: secrets.ScopeWorkspace, WorkspaceID: "workspace-1",
			}},
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
			profile := &models.AgentProfile{
				AgentID: agentID,
				Name:    "Profile with secret",
				EnvVars: []models.ProfileEnvVar{{Key: "API_TOKEN", SecretID: "secret-1"}},
			}
			if err := repo.CreateAgentProfile(ctx, profile); err != nil {
				t.Fatalf("seed profile: %v", err)
			}
			ctrl.secretStore = tt.secretStore
			utility := &recordingProfileDiscoveryUtility{}
			ctrl.hostUtility = utility

			_, err := ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{
				ProfileID: profile.ID, AuthorizationScope: "user-1",
			})
			if !errors.Is(err, ErrInvalidProfileDiscovery) {
				t.Fatalf("FetchProfileDynamicModels error = %v, want invalid discovery context", err)
			}
			if utility.called {
				t.Fatal("provider probe started with an unavailable secret")
			}
		})
	}
}

func TestFetchProfileDynamicModelsDraftCanExplicitlyClearSavedLaunchSettings(t *testing.T) {
	ctrl, repo, ctx, agentID, _ := newProviderTestController(t)
	profile := &models.AgentProfile{
		AgentID:       agentID,
		Name:          "Profile",
		EnvVars:       []models.ProfileEnvVar{{Key: "CODEX_PATH", Value: "/saved/codex"}},
		CLIFlags:      []models.CLIFlag{{Flag: "--profile-catalog=saved", Enabled: true}},
		CommandPrefix: "sandbox --",
	}
	if err := repo.CreateAgentProfile(ctx, profile); err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	utility := &recordingProfileDiscoveryUtility{}
	ctrl.hostUtility = utility
	emptyEnv := []dto.ProfileEnvVarDTO{}
	emptyFlags := []dto.CLIFlagDTO{}
	emptyPrefix := ""

	_, err := ctrl.FetchProfileDynamicModels(ctx, "codex-acp", dto.ProfileCapabilityRequest{
		ProfileID: profile.ID, AuthorizationScope: "user-1",
		LaunchSettings: &dto.ProfileLaunchSettingsRequest{
			EnvVars: &emptyEnv, CLIFlags: &emptyFlags, CommandPrefix: &emptyPrefix,
		},
	})
	if err != nil {
		t.Fatalf("FetchProfileDynamicModels with explicit clears: %v", err)
	}
	if len(utility.request.Context.Env) != 0 || len(utility.request.Context.CLIFlags) != 0 || len(utility.request.Context.CommandPrefix) != 0 {
		t.Fatalf("launch context retained saved values after clear: %#v", utility.request.Context)
	}
}
