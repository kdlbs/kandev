// Package mcp adapts external workspace MCP management to the native catalog
// and typed selection services. External grants never replace native authority.
package mcp

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	"github.com/kandev/kandev/internal/agent/settings/controller"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/externalagent/safety"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

var (
	ErrUnauthorized          = errors.New("external MCP identity is required")
	ErrForbidden             = errors.New("external MCP management is forbidden")
	ErrNotFound              = errors.New("external MCP resource is unavailable")
	ErrInvalidInput          = errors.New("external MCP input is invalid")
	ErrUnavailable           = errors.New("external MCP management is unavailable")
	ErrConnectionUnavailable = errors.New("MCP connection cannot be replaced safely")
	ErrBindingsUnavailable   = errors.New("MCP secret bindings cannot be replaced safely")
)

var (
	externalGrantWorkspaces    = store.ExternalAgentGrantWorkspaces
	externalGrantAgentProfiles = store.ExternalAgentGrantAgentProfiles
)

// Caller is built from authenticated request context and external-agent
// middleware. HTTP adapters must not populate either field from the request.
type Caller struct {
	Identity authn.Identity
	Binding  authn.ExternalAgentBinding
}

// WorkspaceAccess is the live native workspace-scope guard.
type WorkspaceAccess interface {
	AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error
}

// ProfileAccess resolves the canonical profile owner before selection writes.
type ProfileAccess interface {
	ProfileOwnership(context.Context, string) (controller.ProfileOwnership, error)
}

// SecretReferenceVisibility reports whether the current caller can currently
// see a secret reference in the workspace. Implementations must not return or
// log the referenced value.
type SecretReferenceVisibility interface {
	SecretReferenceVisible(context.Context, string, string) bool
}

// Definition is one external-safe catalog projection. Unavailable lists field
// paths whose saved value is hidden because it cannot be projected safely.
type Definition struct {
	*mcpconfig.MCPServerDefinition
	Unavailable []string `json:"unavailable,omitempty"`
}

// Service authorizes external workspace MCP calls and delegates to the same
// configured native services as the browser settings routes.
type Service struct {
	catalog    *mcpconfig.CatalogService
	selections *mcpconfig.SelectionService
	workspaces WorkspaceAccess
	profiles   ProfileAccess
	references SecretReferenceVisibility
}

// SetReferenceVisibility installs the live secret-reference guard. Without a
// guard, secret binding identifiers are concealed.
func (s *Service) SetReferenceVisibility(visibility SecretReferenceVisibility) {
	s.references = visibility
}

func NewService(
	catalog *mcpconfig.CatalogService,
	selections *mcpconfig.SelectionService,
	workspaces WorkspaceAccess,
	profiles ProfileAccess,
) *Service {
	return &Service{catalog: catalog, selections: selections, workspaces: workspaces, profiles: profiles}
}

// CatalogAvailable reports whether the native catalog dependency is wired.
func (s *Service) CatalogAvailable() bool {
	return s != nil && s.catalog != nil
}

// SelectionsAvailable reports whether the native selection dependency is wired.
func (s *Service) SelectionsAvailable() bool {
	return s != nil && s.selections != nil && s.profiles != nil
}

// CreateServerRequest carries caller-owned catalog input. Ownership is derived
// by the native catalog service from current authority.
type CreateServerRequest struct {
	RuntimeName    string
	DisplayName    string
	Description    string
	Enabled        *bool
	ExecutionMode  mcpconfig.ExecutionMode
	Transport      mcpconfig.ServerType
	Connection     mcpconfig.MCPServerConfiguration
	SecretBindings []mcpconfig.MCPSecretBinding
}

// UpdateServerRequest carries optional catalog changes and the required
// revision fence.
type UpdateServerRequest struct {
	ExpectedRevision int64
	RuntimeName      *string
	DisplayName      *string
	Description      *string
	Enabled          *bool
	ExecutionMode    *mcpconfig.ExecutionMode
	Transport        *mcpconfig.ServerType
	Connection       *mcpconfig.MCPServerConfiguration
	SecretBindings   *[]mcpconfig.MCPSecretBinding
}

func (s *Service) ListServers(
	ctx context.Context,
	caller Caller,
	workspaceID string,
) ([]*Definition, error) {
	if err := s.authorize(ctx, caller, workspaceID, authz.ScopeWorkspaceRead,
		externalGrantWorkspaces, store.ExternalAgentGrantConfigureExecution); err != nil {
		return nil, err
	}
	if s.catalog == nil {
		return nil, ErrUnavailable
	}
	definitions, err := s.catalog.List(ctx, workspaceID)
	if err != nil {
		return nil, mapCatalogError(err)
	}
	result := make([]*Definition, 0, len(definitions))
	for _, definition := range definitions {
		if definition != nil {
			result = append(result, s.projectDefinition(ctx, workspaceID, definition))
		}
	}
	return result, nil
}

func (s *Service) GetServer(
	ctx context.Context,
	caller Caller,
	workspaceID, serverID string,
) (*Definition, error) {
	if err := s.authorize(ctx, caller, workspaceID, authz.ScopeWorkspaceRead,
		externalGrantWorkspaces, store.ExternalAgentGrantConfigureExecution); err != nil {
		return nil, err
	}
	if s.catalog == nil {
		return nil, ErrUnavailable
	}
	if strings.TrimSpace(serverID) == "" {
		return nil, ErrInvalidInput
	}
	definition, err := s.catalog.Get(ctx, workspaceID, serverID)
	if err != nil {
		return nil, mapCatalogError(err)
	}
	if definition == nil || definition.WorkspaceID != workspaceID || definition.ID != serverID {
		return nil, ErrNotFound
	}
	return s.projectDefinition(ctx, workspaceID, definition), nil
}

func (s *Service) CreateServer(
	ctx context.Context,
	caller Caller,
	workspaceID string,
	request CreateServerRequest,
) (*Definition, error) {
	if err := s.authorize(ctx, caller, workspaceID, authz.ScopeWorkspaceManage,
		externalGrantWorkspaces, store.ExternalAgentGrantConfigureExecution); err != nil {
		return nil, err
	}
	if s.catalog == nil {
		return nil, ErrUnavailable
	}
	if err := validateConnectionWrite(request.Connection); err != nil {
		return nil, err
	}
	definition, err := s.catalog.Create(ctx, mcpconfig.CreateDefinitionInput{
		WorkspaceID: workspaceID, RuntimeName: request.RuntimeName,
		DisplayName: request.DisplayName, Description: request.Description,
		Enabled: request.Enabled, ExecutionMode: request.ExecutionMode,
		Transport: request.Transport, Configuration: request.Connection,
		SecretBindings: request.SecretBindings,
	})
	if err != nil {
		return nil, mapCatalogError(err)
	}
	return s.projectDefinition(ctx, workspaceID, definition), nil
}

func (s *Service) UpdateServer(
	ctx context.Context,
	caller Caller,
	workspaceID, serverID string,
	request UpdateServerRequest,
) (*Definition, error) {
	if err := s.authorize(ctx, caller, workspaceID, authz.ScopeWorkspaceManage,
		externalGrantWorkspaces, store.ExternalAgentGrantConfigureExecution); err != nil {
		return nil, err
	}
	if s.catalog == nil {
		return nil, ErrUnavailable
	}
	if strings.TrimSpace(serverID) == "" || request.ExpectedRevision <= 0 {
		return nil, ErrInvalidInput
	}
	if request.Connection != nil {
		if err := s.requireReplaceableConnection(ctx, workspaceID, serverID, request.ExpectedRevision); err != nil {
			return nil, err
		}
		if err := validateConnectionWrite(*request.Connection); err != nil {
			return nil, err
		}
	}
	if request.SecretBindings != nil {
		if err := s.requireVisibleBindingReplacement(
			ctx, workspaceID, serverID, request.ExpectedRevision,
		); err != nil {
			return nil, err
		}
	}
	definition, err := s.catalog.Update(ctx, mcpconfig.UpdateDefinitionInput{
		WorkspaceID: workspaceID, ID: serverID, ExpectedRevision: request.ExpectedRevision,
		RuntimeName: request.RuntimeName, DisplayName: request.DisplayName,
		Description: request.Description, Enabled: request.Enabled,
		ExecutionMode: request.ExecutionMode, Transport: request.Transport,
		Configuration: request.Connection, SecretBindings: request.SecretBindings,
	})
	if err != nil {
		return nil, mapCatalogError(err)
	}
	return s.projectDefinition(ctx, workspaceID, definition), nil
}

func (s *Service) GetProfileSelections(
	ctx context.Context,
	caller Caller,
	workspaceID, profileID string,
) ([]string, error) {
	if err := s.authorizeProfileSelections(ctx, caller, workspaceID, authz.ScopeWorkspaceRead,
		externalGrantWorkspaces, externalGrantAgentProfiles, store.ExternalAgentGrantConfigureExecution,
	); err != nil {
		return nil, err
	}
	if s.selections == nil {
		return nil, ErrUnavailable
	}
	if err := s.verifyGlobalProfile(ctx, profileID); err != nil {
		return nil, err
	}
	snapshot, err := s.selections.ReadSnapshot(ctx, mcpconfig.SelectionOrigin{
		Scope: mcpconfig.SelectionScopeProfile, WorkspaceID: workspaceID, OwnerID: profileID,
	})
	if err != nil {
		return nil, mapSelectionError(err)
	}
	return nonNilIDs(snapshot.DefinitionIDs), nil
}

func (s *Service) ReplaceProfileSelections(
	ctx context.Context,
	caller Caller,
	workspaceID, profileID string,
	expectedDefinitionIDs []string,
	definitionIDs []string,
) ([]string, error) {
	if err := s.authorizeProfileSelections(ctx, caller, workspaceID, authz.ScopeWorkspaceManage,
		externalGrantWorkspaces, externalGrantAgentProfiles, store.ExternalAgentGrantConfigureExecution,
	); err != nil {
		return nil, err
	}
	if s.selections == nil {
		return nil, ErrUnavailable
	}
	if expectedDefinitionIDs == nil {
		return nil, ErrInvalidInput
	}
	if err := s.verifyGlobalProfile(ctx, profileID); err != nil {
		return nil, err
	}
	current, err := s.selections.ReadSnapshot(ctx, mcpconfig.SelectionOrigin{
		Scope: mcpconfig.SelectionScopeProfile, WorkspaceID: workspaceID, OwnerID: profileID,
	})
	if err != nil {
		return nil, mapSelectionError(err)
	}
	if !sameDefinitionSet(current.DefinitionIDs, expectedDefinitionIDs) {
		return nil, mcpconfig.ErrMCPSelectionConflict
	}
	if sameDefinitionSet(current.DefinitionIDs, definitionIDs) {
		return nonNilIDs(current.DefinitionIDs), nil
	}
	snapshot, err := s.selections.ReplaceConditional(ctx, mcpconfig.SelectionOrigin{
		Scope: mcpconfig.SelectionScopeProfile, WorkspaceID: workspaceID, OwnerID: profileID,
	}, definitionIDs, mcpconfig.SelectionCondition{ExpectedDefinitionIDs: &expectedDefinitionIDs})
	if err != nil {
		return nil, mapSelectionError(err)
	}
	return nonNilIDs(snapshot.DefinitionIDs), nil
}

func (s *Service) authorizeProfileSelections(
	ctx context.Context,
	caller Caller,
	workspaceID string,
	scope authz.Scope,
	grants ...string,
) error {
	return s.authorize(ctx, caller, workspaceID, scope, grants...)
}

func (s *Service) authorize(
	ctx context.Context,
	caller Caller,
	workspaceID string,
	scope authz.Scope,
	grants ...string,
) error {
	if err := s.requireCaller(ctx, caller); err != nil {
		return err
	}
	if !allowsAllManagement(caller.Binding, grants...) {
		return ErrForbidden
	}
	if strings.TrimSpace(workspaceID) == "" || !caller.Binding.AllowsWorkspace(workspaceID) {
		return ErrNotFound
	}
	if s.workspaces == nil {
		return ErrUnavailable
	}
	if err := s.workspaces.AuthorizeWorkspaceScope(ctx, workspaceID, scope); err != nil {
		return mapAuthorizationError(err)
	}
	return nil
}

func allowsAllManagement(binding authn.ExternalAgentBinding, grants ...string) bool {
	if len(grants) == 0 {
		return false
	}
	return binding.AllowsManagement(grants[0], grants[1:]...)
}

func (s *Service) requireCaller(ctx context.Context, caller Caller) error {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || !identity.CanUseExternalAgentCredentials() ||
		caller.Identity.UserID != identity.UserID || caller.Identity.TokenID != identity.TokenID ||
		identity.TokenID == "" || caller.Binding.TokenID != identity.TokenID {
		return ErrUnauthorized
	}
	return nil
}

func (s *Service) verifyGlobalProfile(ctx context.Context, profileID string) error {
	if strings.TrimSpace(profileID) == "" {
		return ErrInvalidInput
	}
	if s.profiles == nil {
		return ErrUnavailable
	}
	owner, err := s.profiles.ProfileOwnership(ctx, profileID)
	if err != nil {
		return mapProfileError(err)
	}
	if owner.ID != profileID || owner.WorkspaceID != "" {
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

func mapProfileError(err error) error {
	if errors.Is(err, controller.ErrAgentProfileNotFound) {
		return ErrNotFound
	}
	return err
}

func mapCatalogError(err error) error {
	var conflict *mcpconfig.MCPRevisionConflictError
	switch {
	case errors.As(err, &conflict), errors.Is(err, mcpconfig.ErrMCPRevisionConflict),
		errors.Is(err, mcpconfig.ErrMCPRuntimeNameConflict):
		return err
	case errors.Is(err, mcpconfig.ErrMCPManagementAccess):
		return ErrForbidden
	case errors.Is(err, mcpconfig.ErrMCPWorkspaceAccess), errors.Is(err, mcpconfig.ErrMCPServerDefinitionNotFound):
		return ErrNotFound
	case errors.Is(err, mcpconfig.ErrMCPInvalidDefinition),
		errors.Is(err, mcpconfig.ErrMCPRuntimeNameReserved):
		return ErrInvalidInput
	}
	return err
}

func mapSelectionError(err error) error {
	switch {
	case errors.Is(err, mcpconfig.ErrMCPSelectionConflict):
		return err
	case errors.Is(err, mcpconfig.ErrMCPSelectionOwnerAccess),
		errors.Is(err, mcpconfig.ErrMCPWorkspaceAccess):
		return ErrNotFound
	case errors.Is(err, mcpconfig.ErrMCPSelectionWorkspaceMismatch),
		errors.Is(err, mcpconfig.ErrMCPServerDefinitionNotFound),
		errors.Is(err, mcpconfig.ErrMCPDefinitionDisabled),
		errors.Is(err, mcpconfig.ErrMCPInvalidSelection):
		return ErrInvalidInput
	}
	return err
}

func validateConnectionWrite(configuration mcpconfig.MCPServerConfiguration) error {
	if len(configuration.Env) > 0 || len(configuration.Headers) > 0 || len(configuration.Options) > 0 {
		return ErrInvalidInput
	}
	if safety.URLHasInlineCredentials(configuration.URL) ||
		safety.URLHasInlineCredentials(configuration.PackageRegistry) ||
		safety.TextHasInlineCredentials(configuration.Command) ||
		safety.TextHasInlineCredentials(configuration.PackageExecutable) ||
		safety.ArgumentsHaveInlineCredentials(configuration.Args) ||
		safety.ArgumentsHaveInlineCredentials(configuration.PackageArguments) ||
		safety.ArgumentsHaveInlineCredentials(configuration.PackageRuntimeArguments) {
		return ErrInvalidInput
	}
	return nil
}

// requireReplaceableConnection refuses a full connection replacement when the
// stored definition has native fields the external projection cannot represent.
// A partial metadata edit remains possible because it preserves the stored
// configuration.
func (s *Service) requireReplaceableConnection(
	ctx context.Context, workspaceID, serverID string, expectedRevision int64,
) error {
	current, err := s.catalog.Get(ctx, workspaceID, serverID)
	if err != nil {
		return mapCatalogError(err)
	}
	if current == nil || current.ID != serverID || current.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	if current.Revision != expectedRevision {
		return &mcpconfig.MCPRevisionConflictError{Current: current}
	}
	if len(connectionUnavailableFields(current.Configuration)) > 0 {
		return ErrConnectionUnavailable
	}
	return nil
}

// requireVisibleBindingReplacement refuses to replace a binding list when the
// caller cannot see every current binding. A filtered read cannot express the
// hidden entries, so accepting it would silently delete them.
func (s *Service) requireVisibleBindingReplacement(
	ctx context.Context,
	workspaceID, serverID string,
	expectedRevision int64,
) error {
	current, err := s.catalog.Get(ctx, workspaceID, serverID)
	if err != nil {
		return mapCatalogError(err)
	}
	if current == nil || current.ID != serverID || current.WorkspaceID != workspaceID {
		return ErrNotFound
	}
	if current.Revision != expectedRevision {
		return &mcpconfig.MCPRevisionConflictError{Current: current}
	}
	for _, binding := range current.SecretBindings {
		if !s.referenceVisible(ctx, workspaceID, binding.SecretID) {
			return ErrBindingsUnavailable
		}
	}
	return nil
}

func connectionUnavailableFields(configuration mcpconfig.MCPServerConfiguration) []string {
	var unavailable []string
	redactConnection(configuration, &unavailable)
	return unavailable
}

// projectDefinition builds the allowlisted read model. It copies the native
// definition before clearing unsafe values so repository state is untouched.
func (s *Service) projectDefinition(
	ctx context.Context, workspaceID string, definition *mcpconfig.MCPServerDefinition,
) *Definition {
	projected := cloneDefinition(definition)
	projected.Unavailable = nil
	if projected.MCPServerDefinition == nil {
		return projected
	}
	projected.Configuration = redactConnection(projected.Configuration, &projected.Unavailable)
	projected.SecretBindings = s.visibleBindings(
		ctx, workspaceID, projected.SecretBindings, &projected.Unavailable,
	)
	sort.Strings(projected.Unavailable)
	return projected
}

func (s *Service) visibleBindings(
	ctx context.Context,
	workspaceID string,
	bindings []mcpconfig.MCPSecretBinding,
	unavailable *[]string,
) []mcpconfig.MCPSecretBinding {
	visible := make([]mcpconfig.MCPSecretBinding, 0, len(bindings))
	hidden := false
	for _, binding := range bindings {
		if s.referenceVisible(ctx, workspaceID, binding.SecretID) {
			visible = append(visible, binding)
			continue
		}
		hidden = true
	}
	if hidden {
		*unavailable = append(*unavailable, "secret_bindings")
	}
	if len(visible) == 0 {
		return nil
	}
	return visible
}

func (s *Service) referenceVisible(ctx context.Context, workspaceID, secretID string) bool {
	if s.references == nil {
		return false
	}
	return s.references.SecretReferenceVisible(ctx, workspaceID, secretID)
}

func redactConnection(
	configuration mcpconfig.MCPServerConfiguration, unavailable *[]string,
) mcpconfig.MCPServerConfiguration {
	if len(configuration.Env) > 0 {
		configuration.Env = nil
		*unavailable = append(*unavailable, "connection.env")
	}
	if len(configuration.Headers) > 0 {
		configuration.Headers = nil
		*unavailable = append(*unavailable, "connection.headers")
	}
	if len(configuration.Options) > 0 {
		configuration.Options = nil
		*unavailable = append(*unavailable, "connection.options")
	}
	if safety.URLHasInlineCredentials(configuration.URL) {
		configuration.URL = ""
		*unavailable = append(*unavailable, "connection.url")
	}
	if safety.URLHasInlineCredentials(configuration.PackageRegistry) {
		configuration.PackageRegistry = ""
		*unavailable = append(*unavailable, "connection.package_registry")
	}
	if safety.TextHasInlineCredentials(configuration.Command) {
		configuration.Command = ""
		*unavailable = append(*unavailable, "connection.command")
	}
	if safety.TextHasInlineCredentials(configuration.PackageExecutable) {
		configuration.PackageExecutable = ""
		*unavailable = append(*unavailable, "connection.package_executable")
	}
	if safety.ArgumentsHaveInlineCredentials(configuration.Args) {
		configuration.Args = nil
		*unavailable = append(*unavailable, "connection.args")
	}
	if safety.ArgumentsHaveInlineCredentials(configuration.PackageArguments) {
		configuration.PackageArguments = nil
		*unavailable = append(*unavailable, "connection.package_arguments")
	}
	if safety.ArgumentsHaveInlineCredentials(configuration.PackageRuntimeArguments) {
		configuration.PackageRuntimeArguments = nil
		*unavailable = append(*unavailable, "connection.package_runtime_arguments")
	}
	return configuration
}

func cloneDefinition(definition *mcpconfig.MCPServerDefinition) *Definition {
	result := &Definition{}
	if definition == nil {
		return result
	}
	copied := *definition
	copied.Configuration = cloneConfiguration(definition.Configuration)
	copied.SecretBindings = append([]mcpconfig.MCPSecretBinding{}, definition.SecretBindings...)
	result.MCPServerDefinition = &copied
	return result
}

func cloneConfiguration(configuration mcpconfig.MCPServerConfiguration) mcpconfig.MCPServerConfiguration {
	copied := configuration
	copied.Args = append([]string{}, configuration.Args...)
	copied.Env = cloneStringMap(configuration.Env)
	copied.Headers = cloneStringMap(configuration.Headers)
	copied.Options = cloneAnyMap(configuration.Options)
	copied.PackageRuntimeArguments = append([]string{}, configuration.PackageRuntimeArguments...)
	copied.PackageArguments = append([]string{}, configuration.PackageArguments...)
	return copied
}

func cloneStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	copied := make(map[string]string, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

func cloneAnyMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	copied := make(map[string]any, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

func nonNilIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// sameDefinitionSet compares direct membership as a set. A duplicate ID in the
// request is not a distinct selection.
func sameDefinitionSet(left, right []string) bool {
	if len(uniqueDefinitionIDs(left)) != len(uniqueDefinitionIDs(right)) {
		return false
	}
	seen := make(map[string]struct{}, len(left))
	for _, id := range left {
		seen[id] = struct{}{}
	}
	for _, id := range right {
		if _, ok := seen[id]; !ok {
			return false
		}
	}
	return true
}

func uniqueDefinitionIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	return unique
}
