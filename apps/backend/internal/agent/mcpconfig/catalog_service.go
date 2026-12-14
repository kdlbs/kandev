package mcpconfig

import (
	"context"
	"errors"
	"fmt"
	mcpprofile "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/Masterminds/semver/v3"
	"github.com/google/uuid"
)

var (
	ErrMCPServerDefinitionNotFound = errors.New("mcp server definition not found")
	ErrMCPRuntimeNameReserved      = errors.New("mcp runtime name is reserved")
	ErrMCPRuntimeNameConflict      = errors.New("mcp runtime name already exists")
	ErrMCPInvalidDefinition        = errors.New("invalid mcp server definition")
	ErrMCPDeleteConfirmation       = errors.New("mcp server deletion requires confirmation")
	ErrMCPRevisionConflict         = errors.New("mcp server definition revision conflict")
	ErrMCPWorkspaceAccess          = errors.New("mcp workspace access denied")
	ErrMCPManagementAccess         = errors.New("mcp configuration management denied")
	ErrMCPDefinitionSelected       = errors.New("mcp server definition is selected")
)

// CatalogRepository stores workspace-owned MCP definitions.
type CatalogRepository interface {
	ListMCPServerDefinitions(context.Context, string) ([]*MCPServerDefinition, error)
	GetMCPServerDefinition(context.Context, string, string) (*MCPServerDefinition, error)
	CreateMCPServerDefinition(context.Context, *MCPServerDefinition) error
	UpdateMCPServerDefinition(context.Context, *MCPServerDefinition, int64) error
	DeleteMCPServerDefinition(context.Context, string, string, int64) error
}

// AtomicMCPDefinitionDeletion removes a definition and every typed selection
// that points to it in one database transaction. Stores without this optional
// extension can still use the service-level cleanup fallback.
type AtomicMCPDefinitionDeletion interface {
	DeleteMCPServerDefinitionWithSelections(context.Context, string, string, int64) error
}

// MCPRevisionConflictError describes a stale optimistic-concurrency write.
type MCPRevisionConflictError struct {
	Current *MCPServerDefinition
}

func (e *MCPRevisionConflictError) Error() string { return ErrMCPRevisionConflict.Error() }

func (e *MCPRevisionConflictError) Unwrap() error { return ErrMCPRevisionConflict }

// CatalogService validates and persists MCP definitions without materializing them.
type CatalogService struct {
	automationUsage          func(context.Context, string) (map[string]int, error)
	repo                     CatalogRepository
	authorizer               WorkspaceAuthorizer
	managementAuthorizer     WorkspaceAuthorizer
	teamManagementAuthorizer func(context.Context, string, bool) error
	selectionRepo            SelectionRepository
	secretBindingValidator   func(context.Context, string, string) error
}

func NewCatalogService(repo CatalogRepository) *CatalogService {
	return &CatalogService{repo: repo}
}

func (s *CatalogService) SetWorkspaceAuthorizer(authorizer WorkspaceAuthorizer) {
	s.authorizer = authorizer
}

// SetSelectionRepository enables selection-impact checks and guarded cleanup
// when a catalog definition is deleted.
func (s *CatalogService) SetSelectionRepository(repo SelectionRepository) {
	s.selectionRepo = repo
}

func (s *CatalogService) List(ctx context.Context, workspaceID string) ([]*MCPServerDefinition, error) {
	if err := s.authorize(ctx, workspaceID); err != nil {
		return nil, err
	}
	definitions, err := s.repo.ListMCPServerDefinitions(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	protected := s.authorizeManagement(ctx, workspaceID) == nil
	team := protected || s.authorizeManagement(ctx, workspaceID, true) == nil
	for i, definition := range definitions {
		definitions[i] = cloneDefinition(definition)
		if definitions[i] != nil {
			definitions[i].CanManage = protected || (definitions[i].TeamManaged && team)
		}
	}
	return definitions, nil
}

func (s *CatalogService) Get(ctx context.Context, workspaceID, id string) (*MCPServerDefinition, error) {
	if err := s.authorize(ctx, workspaceID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(id) == "" {
		return nil, ErrMCPServerDefinitionNotFound
	}
	definition, err := s.repo.GetMCPServerDefinition(ctx, workspaceID, id)
	if err != nil {
		if errors.Is(err, ErrMCPServerDefinitionNotFound) {
			return nil, ErrMCPServerDefinitionNotFound
		}
		return nil, err
	}
	if definition == nil {
		return nil, ErrMCPServerDefinitionNotFound
	}
	return s.managementProjection(ctx, definition), nil
}

func (s *CatalogService) Create(ctx context.Context, input CreateDefinitionInput) (*MCPServerDefinition, error) {
	// Caller-created definitions always receive a new identity; only the trusted importer supplies IDs.
	input.ID = ""
	if err := s.authorizeManagement(ctx, input.WorkspaceID); err != nil {
		if err := s.authorizeManagement(ctx, input.WorkspaceID, true); err != nil {
			return nil, err
		}
		input.TeamManaged = true
	}
	return s.createDefinition(ctx, input, false)
}

// createDefinition also serves the trusted startup importer, which preserves existing
// access and imported references without granting caller-facing management authority.
func (s *CatalogService) createDefinition(ctx context.Context, input CreateDefinitionInput, preserveLegacyCollision bool) (*MCPServerDefinition, error) {
	if err := s.authorize(ctx, input.WorkspaceID); err != nil {
		return nil, err
	}
	definition, err := newDefinition(input, preserveLegacyCollision)
	if err != nil {
		return nil, err
	}
	if !preserveLegacyCollision {
		if err := s.validateChangedSecretBindings(ctx, nil, definition); err != nil {
			return nil, err
		}
	}
	if err := s.ensureRuntimeNameAvailable(ctx, definition.WorkspaceID, definition.NormalizedRuntimeName, ""); err != nil {
		return nil, err
	}
	if err := s.repo.CreateMCPServerDefinition(ctx, definition); err != nil {
		return nil, err
	}
	return s.managementProjection(ctx, definition), nil
}

func (s *CatalogService) Update(ctx context.Context, input UpdateDefinitionInput) (*MCPServerDefinition, error) {
	current, err := s.Get(ctx, input.WorkspaceID, input.ID)
	if err != nil {
		return nil, err
	}
	if err := s.authorizeManagement(ctx, current.WorkspaceID, current.TeamManaged); err != nil {
		return nil, err
	}
	if current.Revision != input.ExpectedRevision {
		return nil, revisionConflict(current)
	}
	candidate := applyDefinitionUpdate(current, input)
	if err := validateDefinition(candidate, false); err != nil {
		return nil, err
	}
	if err := s.validateChangedSecretBindings(ctx, current, candidate); err != nil {
		return nil, err
	}
	if err := s.ensureRuntimeNameAvailable(ctx, candidate.WorkspaceID, candidate.NormalizedRuntimeName, candidate.ID); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateMCPServerDefinition(ctx, candidate, input.ExpectedRevision); err != nil {
		return nil, s.projectConflict(ctx, err)
	}
	return s.managementProjection(ctx, candidate), nil
}

// Delete requires the current revision and explicit confirmation of all selection impacts.
// Automation references remain stored so later resolutions can report missing definitions.
func (s *CatalogService) Delete(ctx context.Context, workspaceID, id string, expectedRevision int64, confirm bool) error {
	current, err := s.Get(ctx, workspaceID, id)
	if err != nil {
		return err
	}
	if err := s.authorizeManagement(ctx, current.WorkspaceID, current.TeamManaged); err != nil {
		return err
	}
	if current.Revision != expectedRevision {
		return revisionConflict(current)
	}
	var impact SelectionImpact
	if s.selectionRepo != nil {
		impact, err = s.selectionRepo.SelectionImpact(ctx, workspaceID, id)
		if err != nil {
			return err
		}
	}
	if s.automationUsage != nil {
		counts, countErr := s.automationUsage(ctx, workspaceID)
		if countErr != nil {
			return countErr
		}
		impact.Automation = counts[id]
	}
	if impact.Total() > 0 && !confirm {
		return &MCPSelectionImpactError{Impact: impact}
	}
	if !confirm {
		return ErrMCPDeleteConfirmation
	}
	if atomic, ok := s.repo.(AtomicMCPDefinitionDeletion); ok && s.selectionRepo != nil {
		return s.projectConflict(ctx, atomic.DeleteMCPServerDefinitionWithSelections(ctx, workspaceID, id, expectedRevision))
	}
	if s.selectionRepo != nil {
		if err := s.selectionRepo.DeleteMCPSelectionsForDefinition(ctx, workspaceID, id); err != nil {
			return err
		}
	}
	return s.projectConflict(ctx, s.repo.DeleteMCPServerDefinition(ctx, workspaceID, id, expectedRevision))
}

func (s *CatalogService) authorize(ctx context.Context, workspaceID string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return fmt.Errorf("%w: workspace id is required", ErrMCPInvalidDefinition)
	}
	if s.authorizer == nil {
		return nil
	}
	if err := s.authorizer(ctx, workspaceID); err != nil {
		return fmt.Errorf("%w: %w", ErrMCPWorkspaceAccess, err)
	}
	return nil
}

func (s *CatalogService) ensureRuntimeNameAvailable(ctx context.Context, workspaceID, normalized, excludeID string) error {
	definitions, err := s.repo.ListMCPServerDefinitions(ctx, workspaceID)
	if err != nil {
		return err
	}
	for _, definition := range definitions {
		if definition != nil && definition.ID != excludeID && definition.NormalizedRuntimeName == normalized {
			return ErrMCPRuntimeNameConflict
		}
	}
	return nil
}

func newDefinition(input CreateDefinitionInput, preserveLegacyCollision bool) (*MCPServerDefinition, error) {
	runtimeName := strings.TrimSpace(input.RuntimeName)
	normalized := normalizeRuntimeName(runtimeName)
	enabled := true
	if input.Enabled != nil {
		enabled = *input.Enabled
	}
	source := input.Source
	if source == "" {
		source = DefinitionSourceCustom
	}
	now := time.Now().UTC()
	definition := &MCPServerDefinition{
		ID:                    strings.TrimSpace(input.ID),
		TeamManaged:           input.TeamManaged && !preserveLegacyCollision,
		WorkspaceID:           strings.TrimSpace(input.WorkspaceID),
		RuntimeName:           runtimeName,
		NormalizedRuntimeName: normalized,
		DisplayName:           strings.TrimSpace(input.DisplayName),
		Description:           strings.TrimSpace(input.Description),
		Enabled:               enabled,
		ExecutionMode:         input.ExecutionMode,
		Transport:             input.Transport,
		Configuration:         cloneConfiguration(input.Configuration),
		SecretBindings:        cloneSecretBindings(input.SecretBindings),
		Source:                source,
		SourceIdentity:        strings.TrimSpace(input.SourceIdentity),
		Revision:              1,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if definition.ID == "" {
		definition.ID = uuid.New().String()
	}
	if err := validateDefinition(definition, preserveLegacyCollision); err != nil {
		return nil, err
	}
	return definition, nil
}

func applyDefinitionUpdate(current *MCPServerDefinition, input UpdateDefinitionInput) *MCPServerDefinition {
	updated := cloneDefinition(current)
	if input.RuntimeName != nil {
		updated.RuntimeName = strings.TrimSpace(*input.RuntimeName)
		updated.NormalizedRuntimeName = normalizeRuntimeName(updated.RuntimeName)
	}
	if input.DisplayName != nil {
		updated.DisplayName = strings.TrimSpace(*input.DisplayName)
	}
	if input.Description != nil {
		updated.Description = strings.TrimSpace(*input.Description)
	}
	if input.Enabled != nil {
		updated.Enabled = *input.Enabled
	}
	if input.ExecutionMode != nil {
		updated.ExecutionMode = *input.ExecutionMode
	}
	if input.Transport != nil {
		updated.Transport = *input.Transport
	}
	if input.Configuration != nil {
		updated.Configuration = cloneConfiguration(*input.Configuration)
	}
	if input.SecretBindings != nil {
		updated.SecretBindings = cloneSecretBindings(*input.SecretBindings)
	}
	if input.Source != nil {
		updated.Source = *input.Source
	}
	if input.SourceIdentity != nil {
		updated.SourceIdentity = strings.TrimSpace(*input.SourceIdentity)
	}
	updated.Revision = current.Revision + 1
	updated.UpdatedAt = time.Now().UTC()
	return updated
}

func validateDefinition(definition *MCPServerDefinition, preserveLegacyCollision bool) error {
	if definition == nil || strings.TrimSpace(definition.WorkspaceID) == "" || definition.ID == "" {
		return ErrMCPInvalidDefinition
	}
	if err := validateNames(definition, preserveLegacyCollision); err != nil {
		return err
	}
	if err := validateTransport(definition); err != nil {
		return err
	}
	if err := validateConfiguration(definition); err != nil {
		return err
	}
	return validateDefinitionBindings(definition)
}

func validateNames(definition *MCPServerDefinition, preserveLegacyCollision bool) error {
	if definition.RuntimeName == "" || len([]rune(definition.RuntimeName)) > 128 {
		return fmt.Errorf("%w: runtime name is required and must be at most 128 characters", ErrMCPInvalidDefinition)
	}
	if definition.NormalizedRuntimeName == "" || hasWhitespace(definition.RuntimeName) {
		return fmt.Errorf("%w: runtime name must not contain whitespace", ErrMCPInvalidDefinition)
	}
	if definition.NormalizedRuntimeName == codexKandevServerName || strings.HasPrefix(definition.NormalizedRuntimeName, codexKandevServerName+".") {
		return ErrMCPRuntimeNameReserved
	}
	if !preserveLegacyCollision && mcpprofile.ReservedBuiltinRuntimeName(definition.RuntimeName) {
		return ErrMCPRuntimeNameReserved
	}
	if definition.DisplayName == "" || len([]rune(definition.DisplayName)) > 200 {
		return fmt.Errorf("%w: display name is required and must be at most 200 characters", ErrMCPInvalidDefinition)
	}
	if len([]rune(definition.Description)) > 5000 {
		return fmt.Errorf("%w: description is too long", ErrMCPInvalidDefinition)
	}
	return nil
}

func validateTransport(definition *MCPServerDefinition) error {
	switch definition.Transport {
	case ServerTypeStdio, ServerTypeHTTP, ServerTypeSSE, ServerTypeStreamableHTTP:
	default:
		return fmt.Errorf("%w: unsupported transport", ErrMCPInvalidDefinition)
	}
	if definition.ExecutionMode == ExecutionModeRemote && definition.Transport == ServerTypeStdio {
		return fmt.Errorf("%w: remote definitions require a network transport", ErrMCPInvalidDefinition)
	}
	if definition.ExecutionMode != ExecutionModeRemote && definition.Transport != ServerTypeStdio {
		return fmt.Errorf("%w: local definitions require stdio transport", ErrMCPInvalidDefinition)
	}
	return nil
}

func validateConfiguration(definition *MCPServerDefinition) error {
	configuration := definition.Configuration
	switch definition.ExecutionMode {
	case ExecutionModeRemote:
		if !validHTTPURL(configuration.URL) {
			return fmt.Errorf("%w: remote URL must use http or https", ErrMCPInvalidDefinition)
		}
	case ExecutionModeManagedPackage:
		if configuration.PackageType != managedPackageTypeNPM || strings.TrimSpace(configuration.PackageName) == "" || !exactPackageVersion(configuration.PackageVersion) {
			return fmt.Errorf("%w: managed packages require an npm name and exact version", ErrMCPInvalidDefinition)
		}
		if configuration.PackageRegistry != "" && !validHTTPURL(configuration.PackageRegistry) {
			return fmt.Errorf("%w: package registry must use http or https", ErrMCPInvalidDefinition)
		}
	case ExecutionModeExistingExecutable:
		if strings.TrimSpace(configuration.Command) == "" {
			return fmt.Errorf("%w: executable command is required", ErrMCPInvalidDefinition)
		}
	default:
		return fmt.Errorf("%w: unsupported execution mode", ErrMCPInvalidDefinition)
	}
	return nil
}

func validateSecretBindings(bindings []MCPSecretBinding) error {
	seen := make(map[string]struct{}, len(bindings))
	for _, binding := range bindings {
		name := strings.TrimSpace(binding.InputName)
		secretID := strings.TrimSpace(binding.SecretID)
		if name == "" || secretID == "" {
			return fmt.Errorf("%w: secret bindings require input and secret identifiers", ErrMCPInvalidDefinition)
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("%w: secret binding inputs must be unique", ErrMCPInvalidDefinition)
		}
		seen[name] = struct{}{}
	}
	return nil
}

func validHTTPURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	return err == nil && (parsed.Scheme == string(ServerTypeHTTP) || parsed.Scheme == "https") && parsed.Host != ""
}

func exactPackageVersion(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	_, err := semver.StrictNewVersion(value)
	return err == nil
}

func normalizeRuntimeName(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func hasWhitespace(value string) bool {
	for _, character := range value {
		if unicode.IsSpace(character) {
			return true
		}
	}
	return false
}

func revisionConflict(current *MCPServerDefinition) error {
	return &MCPRevisionConflictError{Current: cloneDefinition(current)}
}

func cloneDefinition(definition *MCPServerDefinition) *MCPServerDefinition {
	if definition == nil {
		return nil
	}
	clone := *definition
	clone.Configuration = cloneConfiguration(definition.Configuration)
	clone.SecretBindings = cloneSecretBindings(definition.SecretBindings)
	return &clone
}

func cloneConfiguration(configuration MCPServerConfiguration) MCPServerConfiguration {
	clone := configuration
	clone.Args = append([]string(nil), configuration.Args...)
	clone.PackageRuntimeArguments = append([]string(nil), configuration.PackageRuntimeArguments...)
	clone.PackageArguments = append([]string(nil), configuration.PackageArguments...)
	clone.Env = cloneStringMap(configuration.Env)
	clone.Headers = cloneStringMap(configuration.Headers)
	clone.Options = cloneAnyMap(configuration.Options)
	return clone
}

func cloneSecretBindings(bindings []MCPSecretBinding) []MCPSecretBinding {
	return append([]MCPSecretBinding(nil), bindings...)
}

func cloneAnyMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	clone := make(map[string]any, len(values))
	for key, value := range values {
		clone[key] = cloneAny(value)
	}
	return clone
}

func cloneAny(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneAnyMap(typed)
	case []any:
		clone := make([]any, len(typed))
		for index, item := range typed {
			clone[index] = cloneAny(item)
		}
		return clone
	case []string:
		return append([]string(nil), typed...)
	default:
		return value
	}
}
