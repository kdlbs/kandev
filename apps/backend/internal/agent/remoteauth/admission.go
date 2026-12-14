package remoteauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/profileenv"
	runtimeenv "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/environment"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

const (
	methodTypeEnv   = "env"
	methodTypeFiles = "files"
)

// ErrAdmissionRefused is the stable class for a remote authentication
// admission failure. Callers may map it to a domain-specific workflow error;
// the wrapped text never contains credential values or secret identifiers.
var ErrAdmissionRefused = errors.New("remote authentication admission refused")

// AdmissionInput carries the authorized settings needed to prove that a
// remote executor has at least one usable authentication route.
type AdmissionInput struct {
	AgentID         string
	ProfileEnvVars  []models.ProfileEnvVar
	ExecutorEnvVars []models.ProfileEnvVar
	ExecutorConfig  map[string]string
	// AuthMode is the effective agent authentication mode. Empty keeps the
	// managed contract for existing callers.
	AuthMode authmode.Mode
	// WorkspaceID is the task's authorized workspace, used to resolve a
	// workspace-scoped selected method secret.
	WorkspaceID string
	// ProviderEnvKeys are the selected agent's declared provider
	// authentication keys, used for managed-source precedence.
	ProviderEnvKeys []string
	// ProviderEnvKeyPrefixes are provider key prefixes declared by the agent.
	ProviderEnvKeyPrefixes []string
	Catalog                Catalog
	SecretStore            secrets.SecretStore
	// ValidateOrgSecret checks eligibility and readability without returning a value.
	ValidateOrgSecret func(context.Context, string, string) (bool, error)
	// ValidateWorkspaceSlot checks the selected workspace input without resolving a value.
	ValidateWorkspaceSlot func(context.Context, string, string) error
}

// ValidateCredentialAdmission checks the selected agent profile and executor
// profile without resolving host credentials or contacting the provider.
//
// Every required environment binding is resolved and every explicitly
// configured authentication binding for the selected agent is validated.
// After those checks, at least one file route or nonempty catalog env route
// must remain.
func ValidateCredentialAdmission(ctx context.Context, input AdmissionInput) error {
	ctx = context.WithValue(ctx, orgAdmissionContextKey{}, orgAdmissionValidation{validate: input.ValidateOrgSecret, workspaceID: input.WorkspaceID})
	ctx = context.WithValue(ctx, workspaceSlotAdmissionContextKey{}, workspaceSlotAdmissionValidation{validate: input.ValidateWorkspaceSlot, workspaceID: input.WorkspaceID})
	if err := admissionCanceled(ctx); err != nil {
		return err
	}
	if err := ValidateProxyBindingsConfig(input.ExecutorConfig); err != nil {
		return fmt.Errorf("%w: %v", ErrAdmissionRefused, err)
	}
	bindings, err := ProxyBindingsFromConfig(input.ExecutorConfig)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrAdmissionRefused, err)
	}
	binding, hasProxyBinding := ProxyBindingFor(bindings, input.AgentID)
	if hasProxyBinding {
		if input.AuthMode != "" && input.AuthMode != authmode.Managed {
			return refuse("llm proxy bindings require managed authentication")
		}
		if binding.HasHandle() && input.WorkspaceID == "" {
			return refuse("protected llm proxy handles require a task workspace")
		}
		if proxyBindingConflictsWithProviderEnv(input) {
			return refuse("llm proxy binding conflicts with provider environment for the selected agent")
		}
	}
	// The destination owns provider authentication in executor mode. This
	// branch must precede catalog lookup so agent families without a remote
	// auth spec, such as Copilot, can still launch. Ordinary executor
	// environment bindings are still validated.
	if input.AuthMode == authmode.Executor {
		return validateExecutorModeEnvironment(ctx, input)
	}
	profileEnvVars := admissionEnvVars(input.ProfileEnvVars)
	executorEnvVars := admissionEnvVars(input.ExecutorEnvVars)
	if err := profileenv.Validate(profileEnvVars); err != nil {
		return refuse("invalid agent profile environment: " + err.Error())
	}
	if err := profileenv.Validate(executorEnvVars); err != nil {
		return refuse("invalid executor profile environment: " + err.Error())
	}

	definitions := admissionDefinitions(profileEnvVars, executorEnvVars)
	definitions = runtimeenv.PreferAgentProviderLiterals(definitions,
		admissionProviderKeys(input.ProviderEnvKeys, input.ProviderEnvKeyPrefixes, definitions))
	if err := runtimeenv.Validate(definitions); err != nil {
		return refuse("invalid effective environment: " + err.Error())
	}
	if hasProxyBinding {
		if err := validateProxyBindingReferences(ctx, input, binding); err != nil {
			return err
		}
		if _, err := resolveAdmissionEnvironment(ctx, definitions, input.SecretStore); err != nil {
			return err
		}
		return admissionCanceled(ctx)
	}
	spec, ok := specForAgent(input.Catalog, input.AgentID)
	if !ok {
		return refuse("agent family has no remote credential specification")
	}
	if len(spec.Methods) == 0 {
		return validateMethodsLessAdmission(ctx, definitions, input.SecretStore)
	}

	configuredFiles, configuredSecrets, err := decodeSelectedCredentials(input.ExecutorConfig)
	if err != nil {
		return err
	}
	if err := validateSelectedMethodReferences(spec, configuredFiles, configuredSecrets); err != nil {
		return err
	}
	if err := validateAuthenticationBindingConflicts(definitions, spec, configuredSecrets); err != nil {
		return err
	}
	if err := ensureCredentialReader(ctx, definitions, configuredSecrets, input.SecretStore); err != nil {
		return err
	}
	if err := validateAuthenticationBindings(ctx, spec, configuredSecrets, input.WorkspaceID, input.SecretStore); err != nil {
		return err
	}

	resolved, err := resolveAdmissionEnvironment(ctx, definitions, input.SecretStore)
	if err != nil {
		return err
	}
	if !hasAdmissionRoute(spec, configuredFiles, configuredSecrets, resolved) {
		return refuse("no usable authentication route is configured for the selected agent")
	}
	return admissionCanceled(ctx)
}

func validateExecutorModeEnvironment(ctx context.Context, input AdmissionInput) error {
	profileEnvVars := admissionEnvVars(input.ProfileEnvVars)
	executorEnvVars := admissionEnvVars(input.ExecutorEnvVars)
	if err := profileenv.Validate(profileEnvVars); err != nil {
		return refuse("invalid agent profile environment: " + err.Error())
	}
	if err := profileenv.Validate(executorEnvVars); err != nil {
		return refuse("invalid executor profile environment: " + err.Error())
	}
	definitions := executorModeSlotDefinitions(admissionDefinitions(profileEnvVars, executorEnvVars), input)
	if err := runtimeenv.Validate(definitions); err != nil {
		return refuse("invalid effective environment: " + err.Error())
	}
	if err := ensureCredentialReader(ctx, definitions, nil, input.SecretStore); err != nil {
		return err
	}
	if _, err := resolveAdmissionEnvironment(ctx, definitions, input.SecretStore); err != nil {
		return err
	}
	return admissionCanceled(ctx)
}

func refuse(reason string) error {
	return fmt.Errorf("%w: %s", ErrAdmissionRefused, reason)
}

func admissionCanceled(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: admission canceled: %w", ErrAdmissionRefused, err)
	}
	return nil
}

func validateMethodsLessAdmission(ctx context.Context, definitions []runtimeenv.Definition, store secrets.SecretStore) error {
	if err := ensureCredentialReader(ctx, definitions, nil, store); err != nil {
		return err
	}
	_, err := resolveAdmissionEnvironment(ctx, definitions, store)
	return err
}

func ensureCredentialReader(
	ctx context.Context,
	definitions []runtimeenv.Definition,
	configuredSecrets map[string]string,
	store secrets.SecretStore,
) error {
	if !needsCredentialReads(definitions, configuredSecrets) {
		return nil
	}
	if !credentialActorAvailable(ctx) {
		return refuse("current actor is unavailable for credential admission")
	}
	if store == nil && needsCredentialStore(definitions, configuredSecrets) {
		return refuse("secret store is unavailable")
	}
	return nil
}

func isCancellation(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func specForAgent(catalog Catalog, agentID string) (*Spec, bool) {
	for i := range catalog.Specs {
		if catalog.Specs[i].ID == agentID {
			return &catalog.Specs[i], true
		}
	}
	return nil, false
}

func decodeSelectedCredentials(config map[string]string) ([]string, map[string]string, error) {
	files, err := decodeRemoteCredentialIDs(config["remote_credentials"])
	if err != nil {
		return nil, nil, refuse("invalid remote credential selection")
	}
	secretsByMethod, err := decodeRemoteCredentialSecrets(config["remote_auth_secrets"])
	if err != nil {
		return nil, nil, refuse("invalid remote authentication selection")
	}
	return files, secretsByMethod, nil
}

func validateSelectedMethodReferences(spec *Spec, configuredFiles []string, configuredSecrets map[string]string) error {
	methods := make(map[string]Method, len(spec.Methods))
	for _, method := range spec.Methods {
		methods[method.MethodID] = method
	}
	selectedPrefix := "agent:" + spec.ID + ":"
	for _, rawID := range configuredFiles {
		if rawID == "" {
			continue
		}
		if rawID != strings.TrimSpace(rawID) {
			return refuse("invalid remote credential selection")
		}
		if _, known := methods[rawID]; !known && strings.HasPrefix(rawID, selectedPrefix) {
			return refuse("unknown authentication method for the selected agent")
		}
	}
	for rawMethodID, rawSecretID := range configuredSecrets {
		if rawMethodID == "" {
			return refuse("invalid authentication method selection")
		}
		if rawMethodID != strings.TrimSpace(rawMethodID) {
			return refuse("invalid authentication method selection")
		}
		if rawSecretID != "" && rawSecretID != strings.TrimSpace(rawSecretID) {
			return refuse("invalid authentication binding")
		}
		if _, known := methods[rawMethodID]; !known && strings.HasPrefix(rawMethodID, selectedPrefix) {
			return refuse("unknown authentication method for the selected agent")
		}
	}
	return nil
}

// admissionEnvVars removes declarations that the strict launch resolver also
// skips: blank keys and entries with neither a literal nor a secret value.
func admissionEnvVars(entries []models.ProfileEnvVar) []models.ProfileEnvVar {
	filtered := make([]models.ProfileEnvVar, 0, len(entries))
	for _, entry := range entries {
		if strings.TrimSpace(entry.Key) == "" || (entry.Value == "" && entry.SecretID == "" && entry.WorkspaceSecretSlotID == "") {
			continue
		}
		filtered = append(filtered, entry)
	}
	return filtered
}

func admissionProviderKeys(exact, prefixes []string, definitions []runtimeenv.Definition) map[string]struct{} {
	set := providerEnvKeySet(exact)
	for _, definition := range definitions {
		for _, prefix := range prefixes {
			if prefix != "" && strings.HasPrefix(definition.Key, prefix) {
				if set == nil {
					set = make(map[string]struct{})
				}
				set[definition.Key] = struct{}{}
			}
		}
	}
	return set
}

// proxyBindingConflictsWithProviderEnv reports whether the agent profile or
// executor profile still declares a provider credential for the same agent.
func proxyBindingConflictsWithProviderEnv(input AdmissionInput) bool {
	keys := providerEnvKeySet(input.ProviderEnvKeys)
	prefixes := input.ProviderEnvKeyPrefixes
	for _, definition := range admissionDefinitions(
		admissionEnvVars(input.ProfileEnvVars), admissionEnvVars(input.ExecutorEnvVars)) {
		if _, ok := keys[definition.Key]; ok {
			return true
		}
		for _, prefix := range prefixes {
			if prefix != "" && strings.HasPrefix(definition.Key, prefix) {
				return true
			}
		}
	}
	return false
}

// validateProxyBindingReferences verifies that every selected credential
// reference exists with matching metadata before the proxy becomes the
// credential route. It never decrypts a protected handle.
func validateProxyBindingReferences(ctx context.Context, input AdmissionInput, binding ProxyBinding) error {
	if len(binding.Credentials) == 0 {
		return refuse("llm proxy binding selects no credentials")
	}
	for _, credential := range binding.Credentials {
		if credential.HandleID != "" {
			reader, ok := input.SecretStore.(secrets.LLMProxyHandleMetadataReader)
			if !ok {
				return refuse("protected llm proxy handle storage is unavailable")
			}
			handle, err := reader.GetLLMProxyHandleForWorkspace(ctx, credential.HandleID, credential.WorkspaceID)
			if err != nil {
				return refuse("protected llm proxy handle is unavailable or not authorized")
			}
			if handle.RouteID != credential.RouteID || handle.AuthKind != string(credential.AuthKind) {
				return refuse("protected llm proxy handle metadata does not match the selected route")
			}
			if input.WorkspaceID != "" && credential.WorkspaceID != input.WorkspaceID {
				return refuse("protected llm proxy handle belongs to another workspace")
			}
			continue
		}
		if handled, err := validateOrgAdmissionReference(ctx, credential.SecretID); handled {
			if err != nil {
				return refuse("llm proxy credential reference is unavailable")
			}
			continue
		}
		if err := validateProxySecretReference(ctx, input.SecretStore, credential.SecretID, input.WorkspaceID); err != nil {
			return refuse("llm proxy credential reference is unavailable")
		}
	}
	return nil
}

func validateProxySecretReference(
	ctx context.Context,
	store secrets.SecretStore,
	secretID, workspaceID string,
) error {
	if store == nil || strings.TrimSpace(secretID) == "" {
		return errors.New("secret reference is required")
	}
	if strings.TrimSpace(workspaceID) == "" {
		secret, err := store.Get(ctx, secretID)
		if err != nil {
			return err
		}
		if normalizeSecretScope(secret.Scope) != secrets.ScopeGlobal {
			return errors.New("workspace secret requires a task workspace")
		}
		return nil
	}
	if scoped, ok := store.(secrets.ScopedSecretStore); ok {
		secret, err := scoped.GetForWorkspace(ctx, secretID, workspaceID)
		if err != nil {
			return err
		}
		if normalizeSecretScope(secret.Scope) == secrets.ScopeWorkspace && secret.WorkspaceID != workspaceID {
			return errors.New("secret reference belongs to another workspace")
		}
		return nil
	}
	secret, err := store.Get(ctx, secretID)
	if err != nil {
		return err
	}
	if normalizeSecretScope(secret.Scope) != secrets.ScopeGlobal {
		return errors.New("workspace secret requires scoped storage")
	}
	return nil
}

func normalizeSecretScope(scope secrets.SecretScope) secrets.SecretScope {
	if scope == "" {
		return secrets.ScopeGlobal
	}
	return scope
}

func providerEnvKeySet(keys []string) map[string]struct{} {
	if len(keys) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		if strings.TrimSpace(key) != "" {
			set[key] = struct{}{}
		}
	}
	return set
}

func admissionDefinitions(profileEnvVars, executorEnvVars []models.ProfileEnvVar) []runtimeenv.Definition {
	definitions := make([]runtimeenv.Definition, 0, len(profileEnvVars)+len(executorEnvVars))
	definitions = appendProfileDefinitions(definitions, profileEnvVars, runtimeenv.OriginAgentProfile)
	return appendProfileDefinitions(definitions, executorEnvVars, runtimeenv.OriginExecutorProfile)
}

func appendProfileDefinitions(definitions []runtimeenv.Definition, entries []models.ProfileEnvVar, origin string) []runtimeenv.Definition {
	for _, entry := range entries {
		definitions = append(definitions, runtimeenv.Definition{
			Key:                   entry.Key,
			Literal:               entry.Value,
			SecretID:              entry.SecretID,
			WorkspaceSecretSlotID: entry.WorkspaceSecretSlotID,
			Origin:                origin,
		})
	}
	return definitions
}

func needsCredentialReads(definitions []runtimeenv.Definition, configuredSecrets map[string]string) bool {
	for _, definition := range definitions {
		if definition.IsSecret() {
			return true
		}
	}
	for _, secretID := range configuredSecrets {
		if secretID != "" {
			return true
		}
	}
	return false
}

func credentialActorAvailable(ctx context.Context) bool {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok {
		return false
	}
	return identity.Synthetic || strings.TrimSpace(identity.UserID) != ""
}

func validateAuthenticationBindingConflicts(
	definitions []runtimeenv.Definition,
	spec *Spec,
	configuredSecrets map[string]string,
) error {
	if len(configuredSecrets) == 0 {
		return nil
	}
	envVarByMethod := make(map[string]string, len(spec.Methods))
	for _, method := range spec.Methods {
		if method.Type == methodTypeEnv && method.EnvVar != "" {
			envVarByMethod[method.MethodID] = method.EnvVar
		}
	}
	for methodID, secretID := range configuredSecrets {
		if secretID == "" || strings.TrimSpace(secretID) != secretID {
			continue
		}
		envVar, ok := envVarByMethod[methodID]
		if !ok {
			continue
		}
		for _, definition := range definitions {
			if definition.Key != envVar {
				continue
			}
			if definition.SecretID != secretID || definition.Literal != "" {
				return refuse("conflicting authentication bindings for the selected agent")
			}
		}
	}
	return nil
}

func validateAuthenticationBindings(
	ctx context.Context,
	spec *Spec,
	configuredSecrets map[string]string,
	workspaceID string,
	store secrets.SecretStore,
) error {
	if len(configuredSecrets) == 0 {
		return nil
	}
	methods := make(map[string]Method, len(spec.Methods))
	for _, method := range spec.Methods {
		methods[method.MethodID] = method
	}
	for methodID, secretID := range configuredSecrets {
		if secretID == "" {
			continue
		}
		method, known := methods[methodID]
		if !known || method.Type != methodTypeEnv {
			continue
		}
		if secretID != strings.TrimSpace(secretID) {
			return refuse("invalid authentication binding")
		}
		if store == nil {
			return refuse("secret store is unavailable")
		}
		if handled, err := validateOrgAdmissionReference(ctx, secretID); handled {
			if err != nil {
				if isCancellation(err) {
					return fmt.Errorf("%w: authentication binding check canceled: %w", ErrAdmissionRefused, err)
				}
				return refuse("configured authentication binding is empty or unreadable")
			}
			continue
		}
		value, err := revealSelectedBinding(ctx, store, secretID, workspaceID)
		if err != nil {
			if isCancellation(err) {
				return fmt.Errorf("%w: authentication binding check canceled: %w", ErrAdmissionRefused, err)
			}
			return refuse("configured authentication binding is empty or unreadable")
		}
		if strings.TrimSpace(value) == "" || strings.Contains(value, "\x00") {
			return refuse("configured authentication binding is empty or unreadable")
		}
	}
	return nil
}

// revealSelectedBinding resolves one selected method secret using its stored
// scope. A Workspace selection requires the task's authorized workspace.
func revealSelectedBinding(
	ctx context.Context,
	store secrets.SecretStore,
	secretID, workspaceID string,
) (string, error) {
	return secrets.RevealSelected(ctx, store, secretID, workspaceID)
}

func resolveAdmissionEnvironment(ctx context.Context, definitions []runtimeenv.Definition, store secrets.SecretStore) (map[string]bool, error) {
	if len(definitions) == 0 {
		return map[string]bool{}, nil
	}
	validated, err := runtimeenv.Preflight(ctx, definitions, func(ctx context.Context, definition runtimeenv.Definition) (string, bool, error) {
		if err := ctx.Err(); err != nil {
			return "", false, fmt.Errorf("admission canceled: %w", err)
		}
		if definition.WorkspaceSecretSlotID != "" {
			return "", false, validateWorkspaceSlotAdmission(ctx, definition.WorkspaceSecretSlotID)
		}
		if handled, err := validateOrgAdmissionReference(ctx, definition.SecretID); handled {
			return "", false, err
		}
		value, err := revealGlobalSecret(ctx, store, definition.SecretID)
		if err != nil {
			return "", false, err
		}
		if definition.SecretID != "" && (strings.TrimSpace(value) == "" || strings.Contains(value, "\x00")) {
			return "", false, fmt.Errorf("secret value is empty or invalid")
		}
		return value, true, nil
	})
	if err != nil {
		if isCancellation(err) {
			return nil, fmt.Errorf("%w: required environment binding check canceled: %w", ErrAdmissionRefused, err)
		}
		return nil, refuse("required environment binding is unavailable: " + err.Error())
	}
	return validated, nil
}

func revealGlobalSecret(ctx context.Context, store secrets.SecretStore, id string) (string, error) {
	if store == nil {
		return "", fmt.Errorf("secret store is unavailable")
	}
	if scoped, ok := store.(secrets.ScopedSecretStore); ok {
		return scoped.RevealGlobal(ctx, id)
	}
	if err := secrets.ValidateGlobalReference(ctx, store, id); err != nil {
		return "", err
	}
	return store.Reveal(ctx, id)
}

func hasAdmissionRoute(
	spec *Spec,
	configuredFiles []string,
	configuredSecrets map[string]string,
	resolved map[string]bool,
) bool {
	fileSelection := make(map[string]struct{}, len(configuredFiles))
	for _, methodID := range configuredFiles {
		fileSelection[methodID] = struct{}{}
	}
	for _, method := range spec.Methods {
		switch method.Type {
		case methodTypeEnv:
			if resolved[method.EnvVar] {
				return true
			}
			if configuredSecrets[method.MethodID] != "" {
				return true
			}
		case methodTypeFiles:
			if _, ok := fileSelection[method.MethodID]; ok {
				return true
			}
		}
	}
	return false
}

func decodeRemoteCredentialIDs(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, err
	}
	return values, nil
}

func decodeRemoteCredentialSecrets(raw string) (map[string]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var values map[string]*string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, err
	}
	result := make(map[string]string, len(values))
	for key, value := range values {
		if value != nil {
			result[key] = *value
		}
	}
	return result, nil
}
