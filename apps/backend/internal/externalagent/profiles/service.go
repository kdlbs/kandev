// Package profiles adapts external agent profile operations to the native
// settings controller and Office agent service.
package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/settings/controller"
	"github.com/kandev/kandev/internal/agent/settings/dto"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	officeagents "github.com/kandev/kandev/internal/office/agents"
	officemodels "github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const managementGrantFamily = store.ExternalAgentGrantAgentProfiles

var (
	ErrUnauthorized            = errors.New("external profile identity is required")
	ErrForbidden               = errors.New("external profile management is forbidden")
	ErrNotFound                = errors.New("external profile is unavailable")
	ErrInvalidInput            = errors.New("external profile input is invalid")
	ErrUnavailable             = errors.New("external profile management is unavailable")
	ErrOfficeProfileValidation = errors.New("external Office agent profile input is invalid")
	ErrOfficeProfileConflict   = errors.New("external Office agent profile conflicts with current state")
)

var officeProfileValidationErrors = []error{
	officeagents.ErrAgentNameRequired,
	officeagents.ErrAgentRoleInvalid,
	officeagents.ErrAgentReportsToInvalid,
	officeagents.ErrAgentReportsToSelf,
	officeagents.ErrAgentReportsToCycle,
	officeagents.ErrAgentCEOReportsTo,
}

var officeProfileConflictErrors = []error{
	officeagents.ErrAgentNameAlreadyExists,
	officeagents.ErrAgentCEOAlreadyExists,
}

// Caller is built from authenticated request context and external-agent
// middleware. HTTP adapters must not populate either field from the request.
type Caller struct {
	Identity authn.Identity
	Binding  authn.ExternalAgentBinding
}

// Settings owns global profile discovery, validation, mutations, and
// reference checks.
type Settings interface {
	ListAgents(context.Context) (*dto.ListAgentsResponse, error)
	GetAgent(context.Context, string) (*dto.AgentDTO, error)
	ProfileOwnership(context.Context, string) (controller.ProfileOwnership, error)
	CreateProfile(context.Context, controller.CreateProfileRequest) (*dto.AgentProfileDTO, error)
	UpdateProfile(context.Context, controller.UpdateProfileRequest) (*dto.AgentProfileDTO, error)
	DeleteProfile(context.Context, string, bool) (*dto.AgentProfileDTO, error)
}

// OfficeAgents provides workspace-scoped Office identities. The returned
// row's ID, AgentID, and WorkspaceID are checked against the canonical
// settings store before a mutation is dispatched.
type OfficeAgents interface {
	ListAgentInstances(context.Context, string) ([]*officemodels.AgentInstance, error)
	GetAgentFromConfig(context.Context, string) (*officemodels.AgentInstance, error)
	ApplyProfileConfiguration(context.Context, *officemodels.AgentInstance, string) error
	CreateAgentInstanceWithCaller(context.Context, *officemodels.AgentInstance, *officemodels.AgentInstance, string) error
	DeleteAgentInstance(context.Context, string) error
}

// OrganizationAccess is the live native org-scope guard. External token grants
// do not replace this check.
type OrganizationAccess interface {
	AuthorizeOrganization(context.Context, authz.Scope) error
}

// WorkspaceAccess is the owning live workspace-scope guard.
type WorkspaceAccess interface {
	AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error
}

// OfficeWorkspaceAccess resolves the canonical workspace marker used to
// distinguish Office configuration from ordinary Kanban workspaces.
type OfficeWorkspaceAccess interface {
	IsOfficeWorkspace(context.Context, string) (bool, error)
}

// ProfileEventPublisher fans successful profile mutations through the same
// workspace-aware event path as the native settings handlers.
type ProfileEventPublisher interface {
	BroadcastExternalProfileEvent(context.Context, string, *dto.AgentProfileDTO)
}

// Service applies external grants and current account scope before delegating
// to the profile-owning settings or Office service.
type Service struct {
	settings      Settings
	office        OfficeAgents
	organizations OrganizationAccess
	workspaces    WorkspaceAccess
	events        ProfileEventPublisher
	references    SecretReferenceVisibility
}

// SetReferenceVisibility installs the live secret-reference guard. Without a
// guard, saved secret identifiers are concealed.
func (s *Service) SetReferenceVisibility(visibility SecretReferenceVisibility) {
	s.references = visibility
}

func NewService(
	settings Settings,
	office OfficeAgents,
	organizations OrganizationAccess,
	workspaces WorkspaceAccess,
	events ProfileEventPublisher,
) *Service {
	return &Service{
		settings: settings, office: office, organizations: organizations,
		workspaces: workspaces, events: events,
	}
}

// Agent is the external-safe projection of one installed native agent family.
type Agent struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Profiles []Profile `json:"profiles"`
}

// Profile is the explicit external read allowlist. It omits arbitrary provider
// configuration, runtime credentials, tool configuration, and secret-bearing
// profile options. Execution settings appear only for callers that hold the
// configure_execution grant.
type Profile struct {
	ID                string     `json:"id"`
	AgentID           string     `json:"agent_id"`
	Kind              string     `json:"kind"`
	Name              string     `json:"name"`
	Role              string     `json:"role,omitempty"`
	AgentDisplayName  string     `json:"agent_display_name,omitempty"`
	Model             string     `json:"model"`
	FallbackModel     string     `json:"fallback_model,omitempty"`
	AutoFallback      bool       `json:"auto_fallback"`
	RequireExactModel bool       `json:"require_exact_model"`
	Enabled           bool       `json:"enabled"`
	WorkspaceID       string     `json:"workspace_id,omitempty"`
	Execution         *Execution `json:"execution,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// FieldSet records raw JSON member presence. The HTTP adapter must populate it
// from the request object before decoding pointers so explicit false, empty,
// and null values cannot bypass the execution opt-in.
type FieldSet map[string]struct{}

func NewFieldSet(fields ...string) FieldSet {
	set := make(FieldSet, len(fields))
	for _, field := range fields {
		set[field] = struct{}{}
	}
	return set
}

// FieldSetFromJSON preserves JSON member presence before optional fields are
// decoded into pointers. A null value remains present and therefore cannot
// bypass the execution configuration grant.
func FieldSetFromJSON(data []byte) (FieldSet, error) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return nil, err
	}
	if members == nil {
		return nil, ErrInvalidInput
	}
	fields := make(FieldSet, len(members))
	for name := range members {
		fields[name] = struct{}{}
	}
	return fields, nil
}

func (s FieldSet) Has(field string) bool {
	_, ok := s[field]
	return ok
}

type CreateRequest struct {
	Native         controller.CreateProfileRequest
	SuppliedFields FieldSet
}

type UpdateRequest struct {
	Native         controller.UpdateProfileRequest
	SuppliedFields FieldSet
}

type CreateOfficeProfileRequest struct {
	Name           string
	Role           string
	Icon           string
	AgentProfileID string
	SuppliedFields FieldSet
}

var executionFields = map[string]struct{}{
	"execution_grade": {}, "auto_fallback": {}, "require_exact_model": {}, "mode": {},
	"config_options": {}, "allow_indexing": {}, "auto_approve": {}, "cli_passthrough": {},
	"enabled": {}, "cli_flags": {}, "env_vars": {}, "command_prefix": {},
	"removed_workspace_secret_slot_ids": {},
	"provider_kind":                     {}, "provider_base_url": {}, "provider_api_key_secret_id": {},
	"provider_api_key_workspace_slot_id": {}, "provider_api_key_workspace_provided": {},
	"cursor_mcp_auth_enabled": {}, "cursor_plugins_mcp_enabled": {},
	"mcp_selection_mode": {}, "mcp_selected_servers": {}, "copilot_selected_plugins": {},
	"dynamic": {}, "executor_id": {}, "environment_id": {}, "executor_preference": {},
	"environment_bindings":    {},
	"agent_profile_id":        {},
	"devin_sandbox_inherited": {},
}

func (s *Service) ListAgents(ctx context.Context, caller Caller) ([]Agent, error) {
	if err := s.requireCaller(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.authorizeManagement(caller.Binding); err != nil {
		return nil, err
	}
	if err := s.authorizeOrganization(ctx); err != nil {
		return nil, err
	}
	response, err := s.settings.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	if response == nil {
		return []Agent{}, nil
	}
	result := make([]Agent, 0, len(response.Agents))
	for _, agent := range response.Agents {
		result = append(result, projectAgent(agent))
	}
	return result, nil
}

func (s *Service) ListProfiles(
	ctx context.Context,
	caller Caller,
	agentID string,
	includeExecution bool,
) ([]Profile, error) {
	if err := s.requireCaller(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.authorizeManagement(caller.Binding); err != nil {
		return nil, err
	}
	if includeExecution && !allowsExecution(caller.Binding) {
		return nil, ErrForbidden
	}
	if err := s.authorizeOrganization(ctx); err != nil {
		return nil, err
	}
	if strings.TrimSpace(agentID) == "" {
		return nil, ErrInvalidInput
	}
	agent, err := s.settings.GetAgent(ctx, agentID)
	if err != nil {
		return nil, mapProfileNotFound(err)
	}
	if agent == nil || agent.ID != agentID {
		return nil, ErrNotFound
	}
	result := make([]Profile, 0, len(agent.Profiles))
	for _, profile := range agent.Profiles {
		if profile.WorkspaceID == "" && profile.AgentID == agentID {
			projected := projectProfile(&profile)
			if includeExecution {
				projected.Execution = s.executionProjection(ctx, &profile)
			}
			result = append(result, projected)
		}
	}
	return result, nil
}

func (s *Service) ListOfficeProfiles(ctx context.Context, caller Caller, workspaceID string) ([]Profile, error) {
	if err := s.requireCaller(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.authorizeManagement(caller.Binding); err != nil {
		return nil, err
	}
	if err := s.authorizeWorkspace(ctx, caller.Binding, workspaceID); err != nil {
		return nil, err
	}
	if s.office == nil {
		return nil, ErrUnavailable
	}
	profiles, err := s.office.ListAgentInstances(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	result := make([]Profile, 0, len(profiles))
	for _, profile := range profiles {
		if profile == nil || profile.WorkspaceID != workspaceID {
			continue
		}
		result = append(result, projectOfficeProfile(profile))
	}
	return result, nil
}

func (s *Service) CreateProfile(
	ctx context.Context,
	caller Caller,
	agentID string,
	request CreateRequest,
) (*Profile, error) {
	if err := s.authorizeProfileOperation(ctx, caller, ""); err != nil {
		return nil, err
	}
	return s.createGlobalProfile(ctx, caller, agentID, request)
}

func (s *Service) createGlobalProfile(
	ctx context.Context,
	caller Caller,
	agentID string,
	request CreateRequest,
) (*Profile, error) {
	if err := validateFieldSet(request.SuppliedFields, globalCreateFields); err != nil {
		return nil, err
	}
	if strings.TrimSpace(agentID) == "" || strings.TrimSpace(request.Native.Name) == "" {
		return nil, ErrInvalidInput
	}
	if request.Native.AgentID != "" && request.Native.AgentID != agentID {
		return nil, ErrInvalidInput
	}
	if !caller.Binding.AllowsManagement(managementGrantFamily, store.ExternalAgentGrantConfigureExecution) &&
		(containsExecutionField(request.SuppliedFields) || createTouchesExecution(request.Native)) {
		return nil, ErrForbidden
	}
	if err := validateProfileExecutionInput(
		request.Native.EnvVars, request.Native.CLIFlags,
		request.Native.CommandPrefix, request.Native.ProviderBaseURL,
	); err != nil {
		return nil, err
	}
	agent, err := s.settings.GetAgent(ctx, agentID)
	if err != nil {
		return nil, mapProfileNotFound(err)
	}
	if agent == nil || agent.ID != agentID {
		return nil, ErrNotFound
	}
	native := request.Native
	native.AgentID = agentID
	configureExecution := allowsExecution(caller.Binding)
	if !configureExecution {
		native = basicCreateRequest(agentID, request.Native)
	}
	profile, err := s.settings.CreateProfile(ctx, native)
	if err != nil {
		return nil, err
	}
	s.publishProfileEvent(ctx, ws.ActionAgentProfileCreated, profile)
	includeExecution := configureExecution &&
		(containsExecutionField(request.SuppliedFields) || createTouchesExecution(request.Native))
	projected := projectProfile(profile)
	if includeExecution {
		projected.Execution = s.executionProjection(ctx, profile)
	}
	return &projected, nil
}

// CreateOfficeProfile creates a workspace-owned Office identity through the
// native Office service. The request keeps Office defaults and policy under
// the owning service instead of accepting arbitrary runtime configuration.
func (s *Service) CreateOfficeProfile(
	ctx context.Context,
	caller Caller,
	workspaceID string,
	request CreateOfficeProfileRequest,
) (*Profile, error) {
	if err := s.authorizeProfileOperation(ctx, caller, workspaceID); err != nil {
		return nil, err
	}
	if s.office == nil {
		return nil, ErrUnavailable
	}
	if err := validateOfficeCreateRequest(request); err != nil {
		return nil, err
	}
	if hasOfficeExecutionInput(request) && !caller.Binding.AllowsManagement(managementGrantFamily, store.ExternalAgentGrantConfigureExecution) {
		return nil, ErrForbidden
	}
	agent := &officemodels.AgentInstance{
		WorkspaceID: workspaceID,
		Name:        strings.TrimSpace(request.Name),
		Role:        officemodels.AgentRole(strings.TrimSpace(request.Role)),
		Icon:        strings.TrimSpace(request.Icon),
	}
	if strings.TrimSpace(request.AgentProfileID) != "" {
		if err := s.office.ApplyProfileConfiguration(ctx, agent, strings.TrimSpace(request.AgentProfileID)); err != nil {
			return nil, mapProfileNotFound(err)
		}
	}
	if err := s.office.CreateAgentInstanceWithCaller(ctx, agent, nil, ""); err != nil {
		return nil, mapOfficeProfileError(err)
	}
	s.publishProfileEvent(ctx, ws.ActionAgentProfileCreated, officeProfileDTO(agent))
	projected := projectOfficeProfile(agent)
	return &projected, nil
}

func mapOfficeProfileError(err error) error {
	if matchesAnyError(err, officeProfileValidationErrors) {
		return ErrOfficeProfileValidation
	}
	if matchesAnyError(err, officeProfileConflictErrors) {
		return ErrOfficeProfileConflict
	}
	return err
}

func matchesAnyError(err error, candidates []error) bool {
	for _, candidate := range candidates {
		if errors.Is(err, candidate) {
			return true
		}
	}
	return false
}

func (s *Service) UpdateProfile(
	ctx context.Context,
	caller Caller,
	agentID, profileID, workspaceID string,
	request UpdateRequest,
) (*Profile, error) {
	if err := s.requireCaller(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.authorizeManagement(caller.Binding); err != nil {
		return nil, err
	}
	_, err := s.profileOwner(ctx, caller.Binding, agentID, profileID, workspaceID)
	if err != nil {
		return nil, err
	}
	if request.Native.ID != "" && request.Native.ID != profileID {
		return nil, ErrInvalidInput
	}
	if request.Native.Name != nil && strings.TrimSpace(*request.Native.Name) == "" {
		return nil, ErrInvalidInput
	}
	if err := validateFieldSet(request.SuppliedFields, globalUpdateFields); err != nil {
		return nil, err
	}
	configureExecution := allowsExecution(caller.Binding)
	if !configureExecution && (containsExecutionField(request.SuppliedFields) || updateTouchesExecution(request.Native)) {
		return nil, ErrForbidden
	}
	if len(request.Native.RemovedWorkspaceSecretSlotIDs) > 0 && request.Native.EnvVars == nil {
		return nil, ErrInvalidInput
	}
	envVars := request.Native.EnvVars
	if envVars == nil {
		envVars = &[]dto.ProfileEnvVarDTO{}
	}
	cliFlags := []dto.CLIFlagDTO{}
	if request.Native.CLIFlags != nil {
		cliFlags = *request.Native.CLIFlags
	}
	if err := validateProfileExecutionInput(
		*envVars, cliFlags, externalStringPointer(request.Native.CommandPrefix),
		externalStringPointer(request.Native.ProviderBaseURL),
	); err != nil {
		return nil, err
	}
	native := request.Native
	native.ID = profileID
	native.Force = false
	if !configureExecution {
		native = basicUpdateRequest(profileID, request.Native)
	}
	profile, err := s.settings.UpdateProfile(ctx, native)
	if err != nil {
		return nil, err
	}
	s.publishProfileEvent(ctx, ws.ActionAgentProfileUpdated, profile)
	includeExecution := configureExecution &&
		(containsExecutionField(request.SuppliedFields) || updateTouchesExecution(request.Native))
	projected := projectProfile(profile)
	if includeExecution {
		projected.Execution = s.executionProjection(ctx, profile)
	}
	return &projected, nil
}

func (s *Service) DeleteProfile(
	ctx context.Context,
	caller Caller,
	agentID, profileID, workspaceID string,
) (*Profile, error) {
	if err := s.requireCaller(ctx, caller); err != nil {
		return nil, err
	}
	if err := s.authorizeManagement(caller.Binding, store.ExternalAgentGrantDelete); err != nil {
		return nil, err
	}
	owner, err := s.profileOwner(ctx, caller.Binding, agentID, profileID, workspaceID)
	if err != nil {
		return nil, err
	}
	if owner.WorkspaceID != "" {
		profile, err := s.office.GetAgentFromConfig(ctx, profileID)
		if err != nil || profile == nil || profile.ID != profileID ||
			profile.AgentID != owner.AgentID || profile.WorkspaceID != owner.WorkspaceID {
			return nil, ErrNotFound
		}
		if err := s.office.DeleteAgentInstance(ctx, profileID); err != nil {
			return nil, err
		}
		deleted := &dto.AgentProfileDTO{ID: profile.ID, AgentID: profile.AgentID, Name: profile.Name, WorkspaceID: profile.WorkspaceID}
		s.publishProfileEvent(ctx, ws.ActionAgentProfileDeleted, deleted)
		projected := projectOfficeProfile(profile)
		return &projected, nil
	}
	profile, err := s.settings.DeleteProfile(ctx, profileID, false)
	if err != nil {
		return nil, err
	}
	s.publishProfileEvent(ctx, ws.ActionAgentProfileDeleted, profile)
	projected := projectProfile(profile)
	return &projected, nil
}

func (s *Service) profileOwner(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	agentID, profileID, workspaceID string,
) (controller.ProfileOwnership, error) {
	if strings.TrimSpace(agentID) == "" || strings.TrimSpace(profileID) == "" {
		return controller.ProfileOwnership{}, ErrInvalidInput
	}
	if workspaceID == "" {
		if err := s.authorizeOrganization(ctx); err != nil {
			return controller.ProfileOwnership{}, err
		}
	} else {
		if err := s.authorizeWorkspace(ctx, binding, workspaceID); err != nil {
			return controller.ProfileOwnership{}, err
		}
		if err := s.verifyOfficeProfile(ctx, agentID, profileID, workspaceID); err != nil {
			return controller.ProfileOwnership{}, err
		}
	}
	return s.loadProfileOwner(ctx, agentID, profileID, workspaceID)
}

func (s *Service) verifyOfficeProfile(ctx context.Context, agentID, profileID, workspaceID string) error {
	if s.office == nil {
		return ErrUnavailable
	}
	profile, err := s.office.GetAgentFromConfig(ctx, profileID)
	if err != nil || profile == nil || profile.ID != profileID ||
		profile.AgentID != agentID || profile.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	return nil
}

func (s *Service) loadProfileOwner(
	ctx context.Context,
	agentID, profileID, workspaceID string,
) (controller.ProfileOwnership, error) {
	if s.settings == nil {
		return controller.ProfileOwnership{}, ErrUnavailable
	}
	owner, err := s.settings.ProfileOwnership(ctx, profileID)
	if err != nil {
		return controller.ProfileOwnership{}, mapProfileNotFound(err)
	}
	if owner.ID != profileID || owner.AgentID != agentID || owner.WorkspaceID != workspaceID {
		return controller.ProfileOwnership{}, ErrNotFound
	}
	return owner, nil
}

func (s *Service) authorizeProfileOperation(ctx context.Context, caller Caller, workspaceID string, optIns ...string) error {
	if err := s.requireCaller(ctx, caller); err != nil {
		return err
	}
	if err := s.authorizeManagement(caller.Binding, optIns...); err != nil {
		return err
	}
	if workspaceID == "" {
		return s.authorizeOrganization(ctx)
	}
	return s.authorizeWorkspace(ctx, caller.Binding, workspaceID)
}

func (s *Service) requireCaller(ctx context.Context, caller Caller) error {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || !identity.CanUseExternalAgentCredentials() ||
		caller.Identity.UserID != identity.UserID || caller.Identity.TokenID != identity.TokenID ||
		identity.TokenID == "" || caller.Binding.TokenID != identity.TokenID {
		return ErrUnauthorized
	}
	if s == nil || s.settings == nil {
		return ErrUnavailable
	}
	return nil
}

func (s *Service) authorizeManagement(binding authn.ExternalAgentBinding, optIns ...string) error {
	if !binding.AllowsManagement(managementGrantFamily, optIns...) {
		return ErrForbidden
	}
	return nil
}

func allowsExecution(binding authn.ExternalAgentBinding) bool {
	return binding.AllowsManagement(managementGrantFamily, store.ExternalAgentGrantConfigureExecution)
}

func (s *Service) authorizeOrganization(ctx context.Context) error {
	if s.organizations == nil {
		return ErrUnavailable
	}
	if err := s.organizations.AuthorizeOrganization(ctx, authz.ScopeOrgConfigManage); err != nil {
		return mapAuthorizationError(err)
	}
	return nil
}

func (s *Service) authorizeWorkspace(
	ctx context.Context,
	binding authn.ExternalAgentBinding,
	workspaceID string,
) error {
	if workspaceID == "" || !binding.AllowsWorkspace(workspaceID) {
		return ErrNotFound
	}
	if s.workspaces == nil {
		return ErrUnavailable
	}
	if err := s.workspaces.AuthorizeWorkspaceScope(ctx, workspaceID, authz.ScopeWorkspaceManage); err != nil {
		return mapAuthorizationError(err)
	}
	officeAccess, ok := s.workspaces.(OfficeWorkspaceAccess)
	if !ok {
		return ErrUnavailable
	}
	isOffice, err := officeAccess.IsOfficeWorkspace(ctx, workspaceID)
	if err != nil {
		return mapAuthorizationError(err)
	}
	if !isOffice {
		return ErrNotFound
	}
	return nil
}

func mapAuthorizationError(err error) error {
	if taskservice.IsForbidden(err) {
		return ErrForbidden
	}
	if errors.Is(err, repoerrors.ErrWorkspaceNotFound) {
		return ErrNotFound
	}
	return err
}

func mapProfileNotFound(err error) error {
	if errors.Is(err, controller.ErrAgentProfileNotFound) {
		return ErrNotFound
	}
	return err
}

func containsExecutionField(fields FieldSet) bool {
	for field := range fields {
		if _, ok := executionFields[field]; ok {
			return true
		}
	}
	return false
}

var globalCreateFields = fieldsSet(
	"agent_id", "name", "model", "fallback_model",
	"execution_grade", "auto_fallback", "require_exact_model", "mode", "config_options",
	"allow_indexing", "auto_approve", "cli_passthrough", "cli_flags",
	"command_prefix", "provider_kind", "provider_base_url",
	"provider_api_key_secret_id", "provider_api_key_workspace_provided",
	"provider_api_key_workspace_slot_id", "env_vars",
	"cursor_mcp_auth_enabled", "cursor_plugins_mcp_enabled",
	"mcp_selection_mode", "mcp_selected_servers", "copilot_selected_plugins",
)

var globalUpdateFields = fieldsSet(
	"id", "name", "model", "fallback_model",
	"execution_grade", "auto_fallback", "require_exact_model", "mode", "config_options",
	"allow_indexing", "auto_approve", "cli_passthrough", "enabled", "cli_flags",
	"command_prefix", "provider_kind", "provider_base_url", "provider_api_key_secret_id",
	"provider_api_key_workspace_provided", "provider_api_key_workspace_slot_id",
	"env_vars", "removed_workspace_secret_slot_ids",
	"cursor_mcp_auth_enabled", "cursor_plugins_mcp_enabled", "mcp_selection_mode",
	"mcp_selected_servers", "copilot_selected_plugins",
)

func fieldsSet(fields ...string) map[string]struct{} {
	result := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		result[field] = struct{}{}
	}
	return result
}

func validateFieldSet(fields FieldSet, allowed map[string]struct{}) error {
	for field := range fields {
		if _, ok := allowed[field]; !ok {
			return ErrInvalidInput
		}
	}
	return nil
}

func validateOfficeCreateRequest(request CreateOfficeProfileRequest) error {
	if err := validateFieldSet(request.SuppliedFields, officeCreateFields); err != nil {
		return err
	}
	if strings.TrimSpace(request.Name) == "" || strings.TrimSpace(request.Role) == "" {
		return ErrInvalidInput
	}
	return nil
}

var officeCreateFields = fieldsSet("name", "role", "icon", "agent_profile_id")

func hasOfficeExecutionInput(request CreateOfficeProfileRequest) bool {
	return request.SuppliedFields.Has("agent_profile_id") || strings.TrimSpace(request.AgentProfileID) != ""
}

func createTouchesExecution(request controller.CreateProfileRequest) bool {
	return anyValueSet(
		request.ExecutionGrade != "", request.AutoFallback, request.RequireExactModel,
		request.Mode != "", request.ConfigOptions != nil, request.AllowIndexing,
		request.AutoApprove, request.CLIPassthrough, request.CLIFlags != nil,
		request.EnvVars != nil, request.DevinSandboxInherited, request.CommandPrefix != "",
		request.ProviderKind != "", request.ProviderBaseURL != "", request.ProviderAPIKeySecretID != "",
		request.ProviderAPIKeyWorkspaceSlotID != "", request.ProviderAPIKeyWorkspaceProvided != nil,
		request.CursorMCPAuthEnabled != nil, request.CursorPluginsMCPEnabled != nil,
		request.MCPSelectionMode != nil, request.MCPSelectedServers != nil,
		request.CopilotSelectedPlugins != nil, request.Dynamic != nil,
	)
}

func updateTouchesExecution(request controller.UpdateProfileRequest) bool {
	return anyValueSet(
		request.ExecutionGrade != nil, request.AutoFallback != nil, request.RequireExactModel != nil,
		request.Mode != nil, request.ConfigOptions != nil, request.AllowIndexing != nil,
		request.AutoApprove != nil, request.CLIPassthrough != nil, request.Enabled != nil,
		request.CLIFlags != nil, request.EnvVars != nil, request.CommandPrefix != nil,
		request.RemovedWorkspaceSecretSlotIDs != nil,
		request.ProviderKind != nil, request.ProviderBaseURL != nil, request.ProviderAPIKeySecretID != nil,
		request.ProviderAPIKeyWorkspaceSlotID != nil, request.ProviderAPIKeyWorkspaceProvided != nil,
		request.CursorMCPAuthEnabled != nil, request.CursorPluginsMCPEnabled != nil,
		request.MCPSelectionMode != nil, request.MCPSelectedServers != nil,
		request.CopilotSelectedPlugins != nil, request.Dynamic != nil,
	)
}

func anyValueSet(values ...bool) bool {
	for _, value := range values {
		if value {
			return true
		}
	}
	return false
}

func basicCreateRequest(agentID string, request controller.CreateProfileRequest) controller.CreateProfileRequest {
	return controller.CreateProfileRequest{
		AgentID: agentID, Name: request.Name, Model: request.Model, FallbackModel: request.FallbackModel,
	}
}

func basicUpdateRequest(profileID string, request controller.UpdateProfileRequest) controller.UpdateProfileRequest {
	return controller.UpdateProfileRequest{
		ID: profileID, Name: request.Name, Model: request.Model, FallbackModel: request.FallbackModel,
	}
}

func (s *Service) publishProfileEvent(ctx context.Context, action string, profile *dto.AgentProfileDTO) {
	if s.events != nil && profile != nil {
		s.events.BroadcastExternalProfileEvent(ctx, action, profile)
	}
}

func projectAgent(agent dto.AgentDTO) Agent {
	projected := Agent{ID: agent.ID, Name: agent.Name, Profiles: make([]Profile, 0, len(agent.Profiles))}
	for _, profile := range agent.Profiles {
		if profile.WorkspaceID == "" && profile.AgentID == agent.ID {
			projected.Profiles = append(projected.Profiles, projectProfile(&profile))
		}
	}
	return projected
}

func projectProfile(profile *dto.AgentProfileDTO) Profile {
	if profile == nil {
		return Profile{}
	}
	return Profile{
		ID: profile.ID, AgentID: profile.AgentID, Kind: profile.Kind, Name: profile.Name,
		AgentDisplayName: profile.AgentDisplayName, Model: profile.Model, FallbackModel: profile.FallbackModel,
		AutoFallback: profile.AutoFallback, RequireExactModel: profile.RequireExactModel,
		Enabled: profile.Enabled, WorkspaceID: profile.WorkspaceID,
		CreatedAt: profile.CreatedAt, UpdatedAt: profile.UpdatedAt,
	}
}

func projectOfficeProfile(profile *officemodels.AgentInstance) Profile {
	if profile == nil {
		return Profile{}
	}
	kind := "concrete"
	if profile.AgentID == agents.DynamicAgentID {
		kind = "dynamic"
	}
	return Profile{
		ID: profile.ID, AgentID: profile.AgentID, Kind: kind, Name: profile.Name,
		Role:             string(profile.Role),
		AgentDisplayName: profile.AgentDisplayName, Model: profile.Model,
		FallbackModel: profile.FallbackModel, AutoFallback: profile.AutoFallback,
		RequireExactModel: profile.RequireExactModel, Enabled: profile.Enabled,
		WorkspaceID: profile.WorkspaceID, CreatedAt: profile.CreatedAt, UpdatedAt: profile.UpdatedAt,
	}
}

func officeProfileDTO(profile *officemodels.AgentInstance) *dto.AgentProfileDTO {
	if profile == nil {
		return nil
	}
	return &dto.AgentProfileDTO{
		ID: profile.ID, AgentID: profile.AgentID, Name: profile.Name,
		AgentDisplayName: profile.AgentDisplayName, Model: profile.Model,
		FallbackModel: profile.FallbackModel, AutoFallback: profile.AutoFallback,
		RequireExactModel: profile.RequireExactModel, Enabled: profile.Enabled,
		WorkspaceID: profile.WorkspaceID, CreatedAt: profile.CreatedAt, UpdatedAt: profile.UpdatedAt,
	}
}
