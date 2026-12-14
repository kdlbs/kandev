package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/settings/controller"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/auth/authn"
)

type allowSecretReferences struct{}

func (allowSecretReferences) SecretReferenceVisible(context.Context, string) bool { return true }

type denySecretReferences struct{}

func (denySecretReferences) SecretReferenceVisible(context.Context, string) bool { return false }

func executionProfileFixture() (*settingsFixture, *authorizationFixture, *eventFixture, *Service) {
	settings := &settingsFixture{
		agent: &dto.AgentDTO{ID: "agent-a", Name: "Claude", Profiles: []dto.AgentProfileDTO{{
			ID: "profile-a", AgentID: "agent-a", Name: "Execution", Enabled: true,
			ExecutionGrade: "standard", Mode: "default",
			EnvVars: []dto.ProfileEnvVarDTO{
				{Key: "LITERAL", Value: "literal-value"},
				{Key: "EMPTY", Value: ""},
				{Key: "BOUND", Value: "stale-secret-text", SecretID: "secret-a"},
				{Key: "LEGACY", Value: "Authorization: Bearer abcdefghijkl"},
				{Key: "WORKSPACE_INPUT", WorkspaceSecretSlotID: "slot-a"},
			},
			ProviderKind: "openai_compatible", ProviderBaseURL: "https://provider.invalid/v1",
			ProviderAPIKeySecretID:        "provider-secret",
			ProviderAPIKeyWorkspaceSlotID: "provider-slot",
			CommandPrefix:                 "sandbox --",
			CLIFlags:                      []dto.CLIFlagDTO{{Flag: "--safe", Enabled: true}},
			MCPSelectionMode:              "selected",
			MCPSelectedServers:            []string{"server-a"},
			CursorMCPAuthEnabled:          true,
			CursorPluginsMCPEnabled:       true,
			CopilotSelectedPlugins:        []string{"plugin-a"},
		}}},
		ownership: controller.ProfileOwnership{ID: "profile-a", AgentID: "agent-a"},
		profile:   &dto.AgentProfileDTO{ID: "profile-a", AgentID: "agent-a", Name: "Execution", Enabled: true},
	}
	authorization := &authorizationFixture{}
	events := &eventFixture{}
	service := NewService(settings, nil, authorization, authorization, events)
	service.SetReferenceVisibility(allowSecretReferences{})
	return settings, authorization, events, service
}

func TestListProfilesExecutionProjectionRequiresGrantAndOmitsBoundValues(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings, _, _, service := executionProfileFixture()

	_, err := service.ListProfiles(
		profileContext(identity), profileCaller(identity, nil, "agent_profiles"), "agent-a", true,
	)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("ListProfiles include_execution without grant = %v, want forbidden", err)
	}

	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")
	profiles, err := service.ListProfiles(profileContext(identity), caller, "agent-a", true)
	if err != nil {
		t.Fatalf("ListProfiles include_execution: %v", err)
	}
	if len(profiles) != 1 || profiles[0].Execution == nil {
		t.Fatalf("profiles = %+v, want one execution projection", profiles)
	}
	encoded, err := json.Marshal(profiles)
	if err != nil {
		t.Fatalf("marshal execution projection: %v", err)
	}
	for _, leaked := range []string{"stale-secret-text", `"provider_api_key_secret_id":"provider-secret"`} {
		if strings.Contains(string(encoded), leaked) {
			t.Fatalf("execution projection leaked %q: %s", leaked, encoded)
		}
	}
	for _, expected := range []string{
		`"value":"literal-value"`, `"key":"EMPTY","value":""`, `"secret_id":"secret-a"`,
		`"workspace_secret_slot_id":"slot-a"`, `"provider_api_key_workspace_provided":true`,
		`"provider_api_key_workspace_slot_id":"provider-slot"`, `"flag":"--safe"`,
		`"execution_grade":"standard"`, `"command_prefix":"sandbox --"`,
		`"env_vars.LEGACY.value"`,
	} {
		if !strings.Contains(string(encoded), expected) {
			t.Fatalf("execution projection missing %s: %s", expected, encoded)
		}
	}
	if strings.Contains(string(encoded), "abcdefghijkl") {
		t.Fatalf("execution projection leaked a legacy credential literal: %s", encoded)
	}

	settings.agent.Profiles[0].ProviderAPIKeyWorkspaceSlotID = ""
	settings.agent.Profiles[0].ProviderAPIKeySecretID = "direct-secret"
	profiles, err = service.ListProfiles(profileContext(identity), caller, "agent-a", true)
	if err != nil {
		t.Fatalf("ListProfiles direct provider reference: %v", err)
	}
	encoded, err = json.Marshal(profiles)
	if err != nil {
		t.Fatalf("marshal direct provider projection: %v", err)
	}
	if !strings.Contains(string(encoded), `"provider_api_key_secret_id":"direct-secret"`) ||
		strings.Contains(string(encoded), `"provider_api_key_workspace_provided":true`) {
		t.Fatalf("direct provider projection = %s", encoded)
	}

	settings.agent.Profiles[0].ProviderBaseURL = "https://user:password@provider.invalid/v1"
	profiles, err = service.ListProfiles(profileContext(identity), caller, "agent-a", true)
	if err != nil {
		t.Fatalf("ListProfiles unsafe provider URL: %v", err)
	}
	encoded, err = json.Marshal(profiles)
	if err != nil {
		t.Fatalf("marshal unsafe execution projection: %v", err)
	}
	if strings.Contains(string(encoded), "user:password") || strings.Contains(string(encoded), "provider.invalid") {
		t.Fatalf("execution projection leaked URL credentials: %s", encoded)
	}
	if !hasUnavailable(profiles[0].Execution, "provider_base_url") {
		t.Fatalf("unsafe provider URL was not marked unavailable: %s", encoded)
	}

	settings.agent.Profiles[0].CommandPrefix = "sandbox --api-key=raw"
	profiles, err = service.ListProfiles(profileContext(identity), caller, "agent-a", true)
	if err != nil {
		t.Fatalf("ListProfiles unsafe command prefix: %v", err)
	}
	encoded, err = json.Marshal(profiles)
	if err != nil {
		t.Fatalf("marshal unsafe command projection: %v", err)
	}
	if strings.Contains(string(encoded), "--api-key") ||
		!hasUnavailable(profiles[0].Execution, "command_prefix") {
		t.Fatalf("unsafe command prefix was not concealed explicitly: %s", encoded)
	}

	service.SetReferenceVisibility(denySecretReferences{})
	profiles, err = service.ListProfiles(profileContext(identity), caller, "agent-a", true)
	if err != nil {
		t.Fatalf("ListProfiles with denied references: %v", err)
	}
	encoded, err = json.Marshal(profiles)
	if err != nil {
		t.Fatalf("marshal denied reference projection: %v", err)
	}
	for _, leaked := range []string{"secret-a", "direct-secret"} {
		if strings.Contains(string(encoded), leaked) {
			t.Fatalf("denied reference %q was exposed: %s", leaked, encoded)
		}
	}
	for _, expected := range []string{
		"env_vars.BOUND.secret_id", "provider_api_key_secret_id",
	} {
		if !hasUnavailable(profiles[0].Execution, expected) {
			t.Fatalf("denied reference did not mark %s unavailable: %s", expected, encoded)
		}
	}
}

func TestCreateProfileExecutionSettingsRoundTripAndGrantBoundProjection(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings, _, _, service := executionProfileFixture()
	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")
	provided := true

	got, err := service.CreateProfile(profileContext(identity), caller, "agent-a", CreateRequest{
		Native: controller.CreateProfileRequest{
			Name: "Execution", EnvVars: []dto.ProfileEnvVarDTO{
				{Key: "LITERAL", Value: "literal-value"},
				{Key: "BOUND", SecretID: "secret-a"},
				{Key: "WORKSPACE_INPUT", WorkspaceProvided: &provided},
			},
			ProviderKind: "openai_compatible", ProviderBaseURL: "https://provider.invalid/v1",
			ProviderAPIKeyWorkspaceProvided: &provided,
		},
		SuppliedFields: NewFieldSet(
			"name", "env_vars", "provider_kind", "provider_base_url",
			"provider_api_key_workspace_provided",
		),
	})
	if err != nil {
		t.Fatalf("CreateProfile execution settings: %v", err)
	}
	if settings.createCalls != 1 || len(settings.createRequest.EnvVars) != 3 {
		t.Fatalf("native create request = %+v, calls=%d", settings.createRequest, settings.createCalls)
	}
	if settings.createRequest.EnvVars[1].SecretID != "secret-a" ||
		settings.createRequest.ProviderAPIKeyWorkspaceProvided == nil ||
		!*settings.createRequest.ProviderAPIKeyWorkspaceProvided {
		t.Fatalf("native workspace intent = %+v", settings.createRequest)
	}
	if got.Execution == nil {
		t.Fatal("explicit execution create did not return the execution projection")
	}

	plain, err := service.CreateProfile(
		profileContext(identity), profileCaller(identity, nil, "agent_profiles"), "agent-a",
		CreateRequest{Native: controller.CreateProfileRequest{Name: "Basic"}, SuppliedFields: NewFieldSet("name")},
	)
	if err != nil {
		t.Fatalf("CreateProfile basic: %v", err)
	}
	if plain.Execution != nil {
		t.Fatal("basic create leaked execution projection")
	}
}

func TestProfileExecutionWritesRejectInlineCredentials(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings, _, _, service := executionProfileFixture()
	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")

	cases := []controller.CreateProfileRequest{
		{Name: "Literal", EnvVars: []dto.ProfileEnvVarDTO{{Key: "TOKEN", Value: "Authorization: Bearer abcdefghijkl"}}},
		{Name: "Command", CommandPrefix: "sandbox --api-key=raw"},
		{Name: "Provider", ProviderKind: "openai_compatible", ProviderBaseURL: "https://user:password@provider.invalid/v1"},
	}
	for _, request := range cases {
		_, err := service.CreateProfile(profileContext(identity), caller, "agent-a", CreateRequest{
			Native: request,
			SuppliedFields: NewFieldSet(
				"name", "env_vars", "command_prefix", "provider_kind", "provider_base_url",
			),
		})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("CreateProfile %q = %v, want invalid input", request.Name, err)
		}
	}
	if settings.createCalls != 0 {
		t.Fatalf("controller create calls = %d, want no dispatch for inline credentials", settings.createCalls)
	}
}

func TestUpdateProfileMapsRemovalIntentAndReturnsExecutionProjection(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings, _, _, service := executionProfileFixture()
	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")
	removed := []string{"slot-a"}
	provided := false

	got, err := service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "", UpdateRequest{
		Native: controller.UpdateProfileRequest{
			EnvVars:                         &[]dto.ProfileEnvVarDTO{{Key: "LITERAL", Value: "updated"}},
			RemovedWorkspaceSecretSlotIDs:   removed,
			ProviderAPIKeyWorkspaceProvided: &provided,
		},
		SuppliedFields: NewFieldSet("env_vars", "removed_workspace_secret_slot_ids", "provider_api_key_workspace_provided"),
	})
	if err != nil {
		t.Fatalf("UpdateProfile removal intent: %v", err)
	}
	if settings.updateCalls != 1 || len(settings.updateRequest.RemovedWorkspaceSecretSlotIDs) != 1 ||
		settings.updateRequest.ProviderAPIKeyWorkspaceProvided == nil ||
		*settings.updateRequest.ProviderAPIKeyWorkspaceProvided {
		t.Fatalf("native update request = %+v, calls=%d", settings.updateRequest, settings.updateCalls)
	}
	if got.Execution == nil {
		t.Fatal("explicit execution update did not return the execution projection")
	}
}

func TestProfileExecutionProjectionScreensFlagsAndCredentialEnvKeys(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings, _, _, service := executionProfileFixture()
	settings.agent.Profiles[0].CLIFlags = []dto.CLIFlagDTO{
		{Flag: "--safe", Enabled: true},
		{Flag: "--api-key=sk-abcdefghijklmnop", Enabled: true},
	}
	settings.agent.Profiles[0].EnvVars = append(settings.agent.Profiles[0].EnvVars,
		dto.ProfileEnvVarDTO{Key: "AWS_SECRET_ACCESS_KEY", Value: "bare-secret-value"})
	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")

	profiles, err := service.ListProfiles(profileContext(identity), caller, "agent-a", true)
	if err != nil {
		t.Fatalf("ListProfiles: %v", err)
	}
	if !hasUnavailable(profiles[0].Execution, "cli_flags") ||
		!hasUnavailable(profiles[0].Execution, "env_vars.AWS_SECRET_ACCESS_KEY.value") {
		t.Fatalf("unsafe flag or env key was not marked unavailable: %+v", profiles[0].Execution.Unavailable)
	}
	encoded, err := json.Marshal(profiles)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, leaked := range []string{"sk-abcdefghijklmnop", "bare-secret-value"} {
		if strings.Contains(string(encoded), leaked) {
			t.Fatalf("execution projection leaked %q: %s", leaked, encoded)
		}
	}
	if !strings.Contains(string(encoded), `"flag":"--safe"`) {
		t.Fatalf("ordinary CLI flag was removed: %s", encoded)
	}

	createCases := []controller.CreateProfileRequest{
		{Name: "Flag", CLIFlags: []dto.CLIFlagDTO{{Flag: "--api-key=sk-abcdefghijklmnop"}}},
		{Name: "Env key", EnvVars: []dto.ProfileEnvVarDTO{{Key: "API_TOKEN", Value: "bare-value"}}},
		{Name: "Empty literal", EnvVars: []dto.ProfileEnvVarDTO{{Key: "EMPTY", Value: ""}}},
	}
	for _, request := range createCases {
		_, err := service.CreateProfile(profileContext(identity), caller, "agent-a", CreateRequest{
			Native: request,
			SuppliedFields: NewFieldSet(
				"name", "cli_flags", "env_vars",
			),
		})
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("CreateProfile %q = %v, want invalid input", request.Name, err)
		}
	}
}

func TestUpdateProfileRejectsRemovalIDsWithoutEnvironmentReplacement(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings, _, _, service := executionProfileFixture()
	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")

	_, err := service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "", UpdateRequest{
		Native: controller.UpdateProfileRequest{
			RemovedWorkspaceSecretSlotIDs: []string{"slot-a"},
		},
		SuppliedFields: NewFieldSet("removed_workspace_secret_slot_ids"),
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateProfile removal-only = %v, want invalid input", err)
	}
	if settings.updateCalls != 0 {
		t.Fatalf("controller update calls = %d, want no dispatch", settings.updateCalls)
	}
}

func hasUnavailable(execution *Execution, field string) bool {
	if execution == nil {
		return false
	}
	for _, value := range execution.Unavailable {
		if value == field {
			return true
		}
	}
	return false
}
