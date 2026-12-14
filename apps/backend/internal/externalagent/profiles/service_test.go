package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/controller"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/dto"
	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
)

type settingsFixture struct {
	agent          *dto.AgentDTO
	ownership      controller.ProfileOwnership
	profile        *dto.AgentProfileDTO
	createRequest  controller.CreateProfileRequest
	updateRequest  controller.UpdateProfileRequest
	deleteForce    bool
	createCalls    int
	updateCalls    int
	deleteCalls    int
	listCalls      int
	getAgentCalls  int
	ownershipCalls int
	createErr      error
	updateErr      error
	deleteErr      error
}

func (f *settingsFixture) ListAgents(context.Context) (*dto.ListAgentsResponse, error) {
	f.listCalls++
	return &dto.ListAgentsResponse{Agents: []dto.AgentDTO{*f.agent}}, nil
}

func (f *settingsFixture) GetAgent(context.Context, string) (*dto.AgentDTO, error) {
	f.getAgentCalls++
	return f.agent, nil
}

func (f *settingsFixture) ProfileOwnership(context.Context, string) (controller.ProfileOwnership, error) {
	f.ownershipCalls++
	return f.ownership, nil
}

func (f *settingsFixture) CreateProfile(_ context.Context, request controller.CreateProfileRequest) (*dto.AgentProfileDTO, error) {
	f.createCalls++
	f.createRequest = request
	return f.profile, f.createErr
}

func (f *settingsFixture) UpdateProfile(_ context.Context, request controller.UpdateProfileRequest) (*dto.AgentProfileDTO, error) {
	f.updateCalls++
	f.updateRequest = request
	return f.profile, f.updateErr
}

func (f *settingsFixture) DeleteProfile(_ context.Context, id string, force bool) (*dto.AgentProfileDTO, error) {
	f.deleteCalls++
	f.deleteForce = force
	return f.profile, f.deleteErr
}

type officeFixture struct {
	profiles    []*officemodels.AgentInstance
	profile     *officemodels.AgentInstance
	created     *officemodels.AgentInstance
	listCalls   int
	getCalls    int
	createCalls int
	applyCalls  int
	deleteCalls int
	createErr   error
	deleteErr   error
}

func (f *officeFixture) ListAgentInstances(_ context.Context, workspaceID string) ([]*officemodels.AgentInstance, error) {
	f.listCalls++
	return f.profiles, nil
}

func (f *officeFixture) GetAgentFromConfig(_ context.Context, _ string) (*officemodels.AgentInstance, error) {
	f.getCalls++
	return f.profile, nil
}

func (f *officeFixture) ApplyProfileConfiguration(_ context.Context, target *officemodels.AgentInstance, _ string) error {
	f.applyCalls++
	target.AgentID = "agent-family"
	return nil
}

func (f *officeFixture) CreateAgentInstanceWithCaller(_ context.Context, agent, caller *officemodels.AgentInstance, _ string) error {
	f.createCalls++
	f.created = agent
	if caller != nil {
		return errors.New("external user creation must not impersonate an Office agent")
	}
	if f.createErr == nil {
		agent.ID = "created-office-profile"
		if agent.AgentID == "" {
			agent.AgentID = "native-default-agent"
		}
		agent.Enabled = true
	}
	return f.createErr
}

func (f *officeFixture) DeleteAgentInstance(context.Context, string) error {
	f.deleteCalls++
	return f.deleteErr
}

type authorizationFixture struct {
	orgErr          error
	workspaceErr    error
	officeWorkspace bool
	orgCalls        int
	workspaceID     string
	workspaceScope  authz.Scope
	workspaceCalls  int
}

func (f *authorizationFixture) AuthorizeOrganization(_ context.Context, scope authz.Scope) error {
	f.orgCalls++
	if scope != authz.ScopeOrgConfigManage {
		return errors.New("unexpected org scope")
	}
	return f.orgErr
}

func (f *authorizationFixture) AuthorizeWorkspaceScope(_ context.Context, workspaceID string, scope authz.Scope) error {
	f.workspaceCalls++
	f.workspaceID = workspaceID
	f.workspaceScope = scope
	return f.workspaceErr
}

func (f *authorizationFixture) IsOfficeWorkspace(context.Context, string) (bool, error) {
	return f.officeWorkspace, nil
}

type eventFixture struct {
	actions  []string
	profiles []dto.AgentProfileDTO
}

func (f *eventFixture) BroadcastExternalProfileEvent(_ context.Context, action string, profile *dto.AgentProfileDTO) {
	f.actions = append(f.actions, action)
	if profile != nil {
		f.profiles = append(f.profiles, *profile)
	}
}

func profileCaller(identity authn.Identity, workspaceIDs []string, grants ...string) Caller {
	return Caller{
		Identity: identity,
		Binding: authn.ExternalAgentBinding{
			TokenID: identity.TokenID, WorkspaceMode: authn.ExternalAgentWorkspaceModeSelected,
			WorkspaceIDs: workspaceIDs, Access: "manage", ManagementGrants: grants,
		},
	}
}

func profileContext(identity authn.Identity) context.Context {
	return authn.WithIdentity(context.Background(), identity)
}

func TestCreateProfileRequiresExecutionOptInForExplicitFalseEmptyAndNullFields(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{agent: &dto.AgentDTO{ID: "agent-a", Name: "Claude"}}
	authorization := &authorizationFixture{}
	events := &eventFixture{}
	service := NewService(settings, nil, authorization, authorization, events)
	caller := profileCaller(identity, nil, "agent_profiles")

	for field, payload := range map[string]string{
		"auto_approve":      `{"auto_approve":false}`,
		"cli_flags":         `{"cli_flags":[]}`,
		"env_vars":          `{"env_vars":null}`,
		"provider_base_url": `{"provider_base_url":""}`,
	} {
		t.Run(field, func(t *testing.T) {
			fields, parseErr := FieldSetFromJSON([]byte(payload))
			if parseErr != nil {
				t.Fatalf("FieldSetFromJSON: %v", parseErr)
			}
			_, err := service.CreateProfile(profileContext(identity), caller, "agent-a", CreateRequest{
				Native:         controller.CreateProfileRequest{AgentID: "agent-a", Name: "New profile"},
				SuppliedFields: fields,
			})
			want := ErrForbidden
			if field == "env_vars" {
				want = ErrInvalidInput
			}
			if !errors.Is(err, want) {
				t.Fatalf("CreateProfile with explicit %s: %v, want %v", field, err, want)
			}
		})
	}
	if settings.createCalls != 0 {
		t.Fatalf("controller create calls = %d, want no dispatch for denied execution fields", settings.createCalls)
	}
	if authorization.orgCalls != 4 {
		t.Fatalf("org guard calls = %d, want one live guard check per attempted operation", authorization.orgCalls)
	}
	if len(events.actions) != 0 {
		t.Fatalf("denied create events = %v, want none", events.actions)
	}
}

func TestProfileFieldAllowlistRejectsUnknownCaseAndEnvironmentValues(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{agent: &dto.AgentDTO{ID: "agent-a", Name: "Claude"}}
	authorization := &authorizationFixture{}
	service := NewService(settings, nil, authorization, authorization, nil)
	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")

	for _, test := range []struct {
		fields  FieldSet
		envVars bool
	}{
		{fields: NewFieldSet("Name")},
		{fields: NewFieldSet("unknown_provider_setting")},
		{fields: NewFieldSet("env_vars"), envVars: true},
	} {
		var envVars []dto.ProfileEnvVarDTO
		if test.envVars {
			envVars = []dto.ProfileEnvVarDTO{{Key: "TOKEN", Value: "credential-value"}}
		}
		_, err := service.CreateProfile(profileContext(identity), caller, "agent-a", CreateRequest{
			Native:         controller.CreateProfileRequest{Name: "Profile", EnvVars: envVars},
			SuppliedFields: test.fields,
		})
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("CreateProfile fields %v = %v, want invalid input", test.fields, err)
		}
	}
	if settings.createCalls != 0 {
		t.Fatalf("controller create calls = %d, want no dispatch for unknown or secret-bearing fields", settings.createCalls)
	}
}

func TestCreateOfficeProfileUsesNativeWorkspaceDefaults(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	office := &officeFixture{}
	authorization := &authorizationFixture{officeWorkspace: true}
	events := &eventFixture{}
	service := NewService(&settingsFixture{}, office, authorization, authorization, events)
	caller := profileCaller(identity, []string{"office-ws"}, "agent_profiles")

	got, err := service.CreateOfficeProfile(profileContext(identity), caller, "office-ws", CreateOfficeProfileRequest{
		Name: "Support agent", Role: string(officemodels.AgentRoleWorker), Icon: "wrench",
		SuppliedFields: NewFieldSet("name", "role", "icon"),
	})
	if err != nil {
		t.Fatalf("CreateOfficeProfile: %v", err)
	}
	if office.createCalls != 1 || office.applyCalls != 0 {
		t.Fatalf("Office create/apply calls = %d/%d, want 1/0", office.createCalls, office.applyCalls)
	}
	if office.created.WorkspaceID != "office-ws" || office.created.Name != "Support agent" ||
		office.created.Role != officemodels.AgentRoleWorker || office.created.Icon != "wrench" {
		t.Fatalf("native Office create input = %+v", office.created)
	}
	if got.ID != "created-office-profile" || got.AgentID != "native-default-agent" || got.WorkspaceID != "office-ws" || !got.Enabled {
		t.Fatalf("Office result = %+v", got)
	}
	if len(events.actions) != 1 || events.actions[0] != ws.ActionAgentProfileCreated {
		t.Fatalf("events = %v, want one profile-created event", events.actions)
	}
}

func TestCreateOfficeProfileRequiresCanonicalOfficeAdmission(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	for _, test := range []struct {
		name         string
		workspace    []string
		workspaceErr error
		office       bool
		want         error
	}{
		{name: "token lacks workspace reach", workspace: nil, office: true, want: ErrNotFound},
		{name: "live workspace authorization denied", workspace: []string{"office-ws"}, workspaceErr: taskservice.ErrForbidden, office: true, want: ErrForbidden},
		{name: "Kanban workspace", workspace: []string{"office-ws"}, office: false, want: ErrNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			office := &officeFixture{}
			authorization := &authorizationFixture{workspaceErr: test.workspaceErr, officeWorkspace: test.office}
			service := NewService(&settingsFixture{}, office, authorization, authorization, nil)
			caller := profileCaller(identity, test.workspace, "agent_profiles")
			_, err := service.CreateOfficeProfile(profileContext(identity), caller, "office-ws", CreateOfficeProfileRequest{
				Name: "Support agent", Role: string(officemodels.AgentRoleWorker), SuppliedFields: NewFieldSet("name", "role"),
			})
			if !errors.Is(err, test.want) {
				t.Fatalf("CreateOfficeProfile error = %v, want %v", err, test.want)
			}
			if office.createCalls != 0 {
				t.Fatalf("Office create calls = %d, want none before admission", office.createCalls)
			}
		})
	}
}

func TestCreateOfficeProfileRequiresExecutionOptInForBaseProfile(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	authorization := &authorizationFixture{officeWorkspace: true}
	office := &officeFixture{}
	service := NewService(&settingsFixture{}, office, authorization, authorization, nil)
	caller := profileCaller(identity, []string{"office-ws"}, "agent_profiles")

	_, err := service.CreateOfficeProfile(profileContext(identity), caller, "office-ws", CreateOfficeProfileRequest{
		Name: "Support agent", Role: string(officemodels.AgentRoleWorker), AgentProfileID: "base-profile",
		SuppliedFields: NewFieldSet("name", "role", "agent_profile_id"),
	})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("CreateOfficeProfile with base profile = %v, want forbidden", err)
	}
	if office.createCalls != 0 || office.applyCalls != 0 {
		t.Fatalf("Office create/apply calls = %d/%d, want none", office.createCalls, office.applyCalls)
	}

	caller = profileCaller(identity, []string{"office-ws"}, "agent_profiles", "configure_execution")
	if _, err := service.CreateOfficeProfile(profileContext(identity), caller, "office-ws", CreateOfficeProfileRequest{
		Name: "Support agent", Role: string(officemodels.AgentRoleWorker), AgentProfileID: "base-profile",
		SuppliedFields: NewFieldSet("name", "role", "agent_profile_id"),
	}); err != nil {
		t.Fatalf("CreateOfficeProfile with execution opt-in: %v", err)
	}
	if office.applyCalls != 1 || office.createCalls != 1 || office.created.AgentID != "agent-family" {
		t.Fatalf("Office apply/create calls = %d/%d, created=%+v", office.applyCalls, office.createCalls, office.created)
	}
}

func TestCreateBasicProfileUsesNativeDefaultsAndProjectsOnlySafeFields(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{
		agent: &dto.AgentDTO{ID: "agent-a", Name: "Claude"},
		profile: &dto.AgentProfileDTO{
			ID: "profile-a", AgentID: "agent-a", Name: "Safe profile", Model: "claude/sonnet",
			FallbackModel: "claude/haiku", Enabled: true, WorkspaceID: "",
			EnvVars:      []dto.ProfileEnvVarDTO{{Key: "TOKEN", Value: "credential-value", SecretID: "secret-a"}},
			ProviderKind: "openai_compatible", ProviderBaseURL: "https://private.invalid/v1",
			ProviderAPIKeySecretID: "api-key-secret", ConfigOptions: map[string]string{"secret_option": "private-value"},
		},
	}
	authorization := &authorizationFixture{}
	events := &eventFixture{}
	service := NewService(settings, nil, authorization, authorization, events)
	caller := profileCaller(identity, nil, "agent_profiles")

	got, err := service.CreateProfile(profileContext(identity), caller, "agent-a", CreateRequest{
		Native:         controller.CreateProfileRequest{Name: "Safe profile", Model: "claude/sonnet"},
		SuppliedFields: FieldSet{"name": {}, "model": {}},
	})
	if err != nil {
		t.Fatalf("CreateProfile: %v", err)
	}
	if settings.createCalls != 1 || settings.createRequest.AgentID != "agent-a" || settings.createRequest.Name != "Safe profile" {
		t.Fatalf("native create request = %+v, calls=%d", settings.createRequest, settings.createCalls)
	}
	if settings.createRequest.AutoApprove || settings.createRequest.CLIPassthrough || settings.createRequest.Mode != "" ||
		settings.createRequest.CLIFlags != nil || settings.createRequest.EnvVars != nil || settings.createRequest.ProviderKind != "" ||
		settings.createRequest.CursorMCPAuthEnabled != nil || settings.createRequest.MCPSelectedServers != nil {
		t.Fatalf("basic create changed native execution defaults: %+v", settings.createRequest)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal public profile: %v", err)
	}
	for _, secret := range []string{"credential-value", "private-value", "private.invalid", "api-key-secret", "secret-a"} {
		if string(encoded) == "" || strings.Contains(string(encoded), secret) {
			t.Fatalf("public profile leaked %q: %s", secret, encoded)
		}
	}
	if len(events.actions) != 1 || events.actions[0] == "" {
		t.Fatalf("successful create event actions = %v", events.actions)
	}
}

func TestUpdateProfileVerifiesStoredAgentBeforeControllerDispatch(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{
		ownership: controller.ProfileOwnership{ID: "profile-a", AgentID: "agent-b"},
		profile:   &dto.AgentProfileDTO{ID: "profile-a", AgentID: "agent-b", Name: "Profile"},
	}
	authorization := &authorizationFixture{}
	service := NewService(settings, nil, authorization, authorization, nil)
	caller := profileCaller(identity, nil, "agent_profiles")
	name := "renamed"
	_, err := service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "", UpdateRequest{
		Native: controller.UpdateProfileRequest{Name: &name}, SuppliedFields: FieldSet{"name": {}},
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateProfile with mismatched stored agent = %v, want ErrNotFound", err)
	}
	if settings.updateCalls != 0 {
		t.Fatalf("controller update calls = %d, want zero", settings.updateCalls)
	}
}

func TestOfficeProfileRequiresTokenReachNativeWorkspaceScopeAndCanonicalIdentity(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{
		ownership: controller.ProfileOwnership{ID: "profile-a", AgentID: "agent-a", WorkspaceID: "workspace-a"},
		profile:   &dto.AgentProfileDTO{ID: "profile-a", AgentID: "agent-a", Name: "Profile", WorkspaceID: "workspace-a"},
	}
	office := &officeFixture{profile: &officemodels.AgentInstance{ID: "profile-a", AgentID: "agent-a", WorkspaceID: "workspace-a"}}
	authorization := &authorizationFixture{workspaceErr: ErrForbidden, officeWorkspace: true}
	service := NewService(settings, office, authorization, authorization, nil)
	caller := profileCaller(identity, []string{"workspace-a"}, "agent_profiles")
	name := "renamed"
	request := UpdateRequest{Native: controller.UpdateProfileRequest{Name: &name}, SuppliedFields: FieldSet{"name": {}}}
	unreachable := profileCaller(identity, []string{"workspace-b"}, "agent_profiles")
	_, err := service.UpdateProfile(profileContext(identity), unreachable, "agent-a", "profile-a", "workspace-a", request)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateProfile outside token reach = %v, want ErrNotFound", err)
	}
	if authorization.workspaceCalls != 0 || office.getCalls != 0 || settings.ownershipCalls != 0 {
		t.Fatalf("dispatch before token reach: scope=%d office=%d settings=%d", authorization.workspaceCalls, office.getCalls, settings.ownershipCalls)
	}

	_, err = service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "workspace-a", request)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("UpdateProfile without live workspace authority = %v, want ErrForbidden", err)
	}
	if office.getCalls != 0 || settings.updateCalls != 0 {
		t.Fatalf("dispatch before workspace authorization: office gets=%d settings updates=%d", office.getCalls, settings.updateCalls)
	}

	authorization.workspaceErr = nil
	office.profile.AgentID = "other-agent"
	_, err = service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "workspace-a", request)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateProfile with mismatched Office agent = %v, want ErrNotFound", err)
	}
	if settings.updateCalls != 0 {
		t.Fatalf("controller update calls = %d, want zero for noncanonical Office identity", settings.updateCalls)
	}
	office.profile.AgentID = "agent-a"
	if _, err := service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "workspace-a", request); err != nil {
		t.Fatalf("UpdateProfile with canonical Office identity: %v", err)
	}
	if settings.updateCalls != 1 {
		t.Fatalf("controller update calls after canonical Office admission = %d, want one", settings.updateCalls)
	}
	if authorization.workspaceID != "workspace-a" || authorization.workspaceScope != authz.ScopeWorkspaceManage {
		t.Fatalf("workspace authority check = %q/%q, want workspace-a/workspace.manage", authorization.workspaceID, authorization.workspaceScope)
	}
	if authorization.orgCalls != 0 {
		t.Fatalf("Office operation used org authority %d times, want workspace authority only", authorization.orgCalls)
	}
}

func TestListOfficeProfilesUsesScopedRowsAndSafeProjection(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{agent: &dto.AgentDTO{ID: "agent-a", Name: "Claude"}}
	office := &officeFixture{profiles: []*officemodels.AgentInstance{
		{ID: "profile-a", AgentID: "agent-a", Name: "Workspace profile", WorkspaceID: "workspace-a", Model: "model-a"},
		{ID: "profile-b", AgentID: "agent-b", Name: "Other workspace profile", WorkspaceID: "workspace-b", EnvVars: []settingsmodels.ProfileEnvVar{{Key: "TOKEN", Value: "credential-value"}}},
	}}
	authorization := &authorizationFixture{officeWorkspace: true}
	service := NewService(settings, office, authorization, authorization, nil)
	caller := profileCaller(identity, []string{"workspace-a"}, "agent_profiles")

	profiles, err := service.ListOfficeProfiles(profileContext(identity), caller, "workspace-a")
	if err != nil {
		t.Fatalf("ListOfficeProfiles: %v", err)
	}
	if len(profiles) != 1 || profiles[0].ID != "profile-a" || profiles[0].WorkspaceID != "workspace-a" {
		t.Fatalf("Office profile projection = %+v, want only canonical workspace-a row", profiles)
	}
	encoded, err := json.Marshal(profiles)
	if err != nil {
		t.Fatalf("marshal Office profiles: %v", err)
	}
	if strings.Contains(string(encoded), "credential-value") || strings.Contains(string(encoded), "TOKEN") {
		t.Fatalf("Office profile projection leaked environment values: %s", encoded)
	}
	if office.listCalls != 1 || settings.listCalls != 0 || authorization.workspaceScope != authz.ScopeWorkspaceManage {
		t.Fatalf("calls: Office list=%d settings list=%d workspace scope=%q", office.listCalls, settings.listCalls, authorization.workspaceScope)
	}
}

func TestDeleteOfficeProfileUsesNativeOfficeCleanupAfterCanonicalAdmission(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{ownership: controller.ProfileOwnership{ID: "profile-a", AgentID: "agent-a", WorkspaceID: "workspace-a"}}
	office := &officeFixture{profile: &officemodels.AgentInstance{ID: "profile-a", AgentID: "agent-a", Name: "Office profile", WorkspaceID: "workspace-a"}}
	authorization := &authorizationFixture{officeWorkspace: true}
	events := &eventFixture{}
	service := NewService(settings, office, authorization, authorization, events)
	caller := profileCaller(identity, []string{"workspace-a"}, "agent_profiles", "delete")

	got, err := service.DeleteProfile(profileContext(identity), caller, "agent-a", "profile-a", "workspace-a")
	if err != nil {
		t.Fatalf("DeleteProfile: %v", err)
	}
	if got == nil || got.ID != "profile-a" || office.deleteCalls != 1 || settings.deleteCalls != 0 {
		t.Fatalf("delete result=%+v Office deletes=%d settings deletes=%d", got, office.deleteCalls, settings.deleteCalls)
	}
	if len(events.actions) != 1 {
		t.Fatalf("Office delete events = %v, want one successful event", events.actions)
	}
}

func TestUpdateProfileWithExecutionOptInUsesNativeUpdateAndPublishesOnlySuccess(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{
		ownership: controller.ProfileOwnership{ID: "profile-a", AgentID: "agent-a"},
		profile:   &dto.AgentProfileDTO{ID: "profile-a", AgentID: "agent-a", Name: "Profile"},
	}
	authorization := &authorizationFixture{}
	events := &eventFixture{}
	service := NewService(settings, nil, authorization, authorization, events)
	caller := profileCaller(identity, nil, "agent_profiles", "configure_execution")
	prefix := "sandbox-launcher --"
	got, err := service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "", UpdateRequest{
		Native:         controller.UpdateProfileRequest{CommandPrefix: &prefix},
		SuppliedFields: FieldSet{"command_prefix": {}},
	})
	if err != nil {
		t.Fatalf("UpdateProfile: %v", err)
	}
	if got == nil || settings.updateCalls != 1 || settings.updateRequest.ID != "profile-a" ||
		settings.updateRequest.CommandPrefix == nil || *settings.updateRequest.CommandPrefix != prefix {
		t.Fatalf("native update request = %+v, calls=%d", settings.updateRequest, settings.updateCalls)
	}
	if len(events.actions) != 1 {
		t.Fatalf("successful update events = %v, want one", events.actions)
	}
	settings.updateErr = errors.New("native validation failed")
	_, err = service.UpdateProfile(profileContext(identity), caller, "agent-a", "profile-a", "", UpdateRequest{
		Native:         controller.UpdateProfileRequest{CommandPrefix: &prefix},
		SuppliedFields: FieldSet{"command_prefix": {}},
	})
	if err == nil || err.Error() != "native validation failed" {
		t.Fatalf("native validation error = %v", err)
	}
	if len(events.actions) != 1 {
		t.Fatalf("failed update events = %v, want no additional event", events.actions)
	}
}

func TestDeleteProfileRequiresDeleteOptInAndNeverForcesNativeDeletion(t *testing.T) {
	identity := authn.Identity{UserID: "user-a", TokenID: "token-a"}
	settings := &settingsFixture{
		ownership: controller.ProfileOwnership{ID: "profile-a", AgentID: "agent-a"},
		profile:   &dto.AgentProfileDTO{ID: "profile-a", AgentID: "agent-a", Name: "In use"},
	}
	authorization := &authorizationFixture{}
	service := NewService(settings, nil, authorization, authorization, nil)

	_, err := service.DeleteProfile(profileContext(identity), profileCaller(identity, nil, "agent_profiles"), "agent-a", "profile-a", "")
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("DeleteProfile without delete opt-in = %v, want ErrForbidden", err)
	}
	if settings.deleteCalls != 0 {
		t.Fatalf("controller delete calls = %d, want zero without delete opt-in", settings.deleteCalls)
	}

	inUse := &controller.ErrProfileInUseDetail{}
	settings.deleteErr = inUse
	_, err = service.DeleteProfile(profileContext(identity), profileCaller(identity, nil, "agent_profiles", "delete"), "agent-a", "profile-a", "")
	if !errors.Is(err, inUse) {
		t.Fatalf("DeleteProfile in-use result = %v, want native conflict %v", err, inUse)
	}
	if settings.deleteCalls != 1 || settings.deleteForce {
		t.Fatalf("native delete calls=%d force=%v, want one non-forced call", settings.deleteCalls, settings.deleteForce)
	}
}
