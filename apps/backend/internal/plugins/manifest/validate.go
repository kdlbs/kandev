package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/kandev/kandev/internal/mcp/toolschema"
)

// idPattern matches the required plugin id shape: lowercase alphanumerics,
// dots, underscores, and hyphens, starting with a lowercase alphanumeric.
var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// actionKeyPattern keeps manifest action keys addressable through the
// /actions/:key route. Reference identities mirror the mention registry's
// canonical identifier grammar so an install cannot succeed with a source
// the host will later omit.
var actionKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
var referenceIdentityPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._:-]{0,127}$`)

// validCategories are the allowed values for Manifest.Categories entries.
var validCategories = map[string]bool{
	"connector":  true,
	"automation": true,
	"tools":      true,
	"analytics":  true,
	"canvas":     true,
	"theme":      true,
}

// validUISurfaces are the allowed values for UIPage.Surface.
var validUISurfaces = map[string]bool{
	"settings":   true,
	"task-panel": true,
	"main-nav":   true,
}

// keybindingIDPattern matches the required UIKeybinding.ID shape: lowercase
// alphanumerics and hyphens, starting with a lowercase letter or digit. IDs
// are plugin-local (unique within the plugin's own keybindings list, not
// globally), so this is deliberately simpler than idPattern.
var keybindingIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// keybindingModifiers are the accepted modifier tokens in a keybinding combo
// (case-insensitive; matched after lowercasing). "mod" is the
// platform-agnostic primary modifier (Cmd on macOS, Ctrl elsewhere) that the
// frontend dispatcher resolves at runtime; the rest are explicit aliases.
// This set must match the public contract in docs/plans/plugins/PLUGIN-API.md
// and the frontend parser (apps/web/lib/keyboard/parse-combo.ts) exactly —
// "control" and "super" are deliberately NOT accepted here even though they'd
// be easy aliases, because the documented grammar only lists
// mod|ctrl|cmd|meta|alt|option|shift.
var keybindingModifiers = map[string]bool{
	"mod":    true,
	"ctrl":   true,
	"cmd":    true,
	"meta":   true,
	"alt":    true,
	"option": true,
	"shift":  true,
}

// keybindingKeys are the accepted non-modifier key tokens in a keybinding
// combo (case-insensitive; matched after lowercasing). This is a
// conservative, documented vocabulary — not an exhaustive KeyboardEvent.key
// mirror — covering: single alphanumeric characters, function keys F1-F12,
// and the common named keys plugins are expected to bind.
var keybindingKeys = buildKeybindingKeySet()

func buildKeybindingKeySet() map[string]bool {
	keys := map[string]bool{
		"enter": true, "escape": true, "esc": true, "tab": true, "space": true,
		"backspace": true, "delete": true, "insert": true,
		"arrowup": true, "arrowdown": true, "arrowleft": true, "arrowright": true,
		"up": true, "down": true, "left": true, "right": true,
		"home": true, "end": true, "pageup": true, "pagedown": true,
		"comma": true, "period": true, "slash": true, "backslash": true,
		"semicolon": true, "quote": true, "minus": true, "equal": true,
		"bracketleft": true, "bracketright": true, "backquote": true,
	}
	for c := 'a'; c <= 'z'; c++ {
		keys[string(c)] = true
	}
	for c := '0'; c <= '9'; c++ {
		keys[string(c)] = true
	}
	for i := 1; i <= 12; i++ {
		keys[fmt.Sprintf("f%d", i)] = true
	}
	return keys
}

// shiftAlteredKeys are non-modifier key tokens whose printable character
// changes when Shift is physically held on a standard keyboard layout (e.g.
// "1" reports as "!", "slash" reports as "?"). The frontend dispatcher
// matches a combo against `KeyboardEvent.key`, so a stored default like
// "shift+1" or "mod+shift+slash" can never fire: Shift held down means the
// browser reports the shifted character, not the token validated here.
// Rejected at registration time so plugin authors get an actionable error
// instead of a keybinding that silently never dispatches. Letters are exempt
// because matching lowercases both sides; named/function keys are exempt
// because Shift doesn't change their `KeyboardEvent.key`. Must be kept in
// sync with the frontend's SHIFT_ALTERED_KEY_TOKENS in
// apps/web/lib/keyboard/parse-combo.ts.
var shiftAlteredKeys = buildShiftAlteredKeySet()

func buildShiftAlteredKeySet() map[string]bool {
	keys := map[string]bool{
		"comma": true, "period": true, "slash": true, "backslash": true,
		"semicolon": true, "quote": true, "minus": true, "equal": true,
		"bracketleft": true, "bracketright": true, "backquote": true,
	}
	for c := '0'; c <= '9'; c++ {
		keys[string(c)] = true
	}
	return keys
}

// Validate checks the manifest against the plugin registration rules
// described in docs/specs/plugins/requirements/plugins.md. It returns nil if the manifest
// is well-formed, or a joined error describing every violation found.
func (m *Manifest) Validate() error {
	if m.PackageKind != "" {
		return errors.New("explicit package kind requires verified archive admission")
	}
	var errs []error
	errs = append(errs, m.validateIdentity()...)
	errs = append(errs, m.validateVersion()...)
	errs = append(errs, m.validateRuntimeType()...)
	if m.IsManaged() {
		errs = append(errs, m.validateManagedRuntime()...)
	} else if !m.IsThemeDistribution() {
		errs = append(errs, m.validateEndpoints()...)
	}
	errs = append(errs, m.validateCategories()...)
	errs = append(errs, m.validateRepoURL()...)
	errs = append(errs, m.validateUIPages()...)
	errs = append(errs, m.validateUIBundle()...)
	errs = append(errs, m.validateFileViewers()...)
	errs = append(errs, m.validateWebApps()...)
	errs = append(errs, m.validateUIKeybindings()...)
	errs = append(errs, m.validateAuthContract()...)
	errs = append(errs, m.validateWebhooks()...)
	errs = append(errs, m.validateActions()...)
	errs = append(errs, m.validateNotificationFormatters()...)
	errs = append(errs, m.validateSidebarGroupings()...)
	errs = append(errs, m.validateAutomationConditions()...)
	errs = append(errs, m.validateCapabilityMinimumVersions()...)
	errs = append(errs, m.validateRepositoryProviders()...)
	errs = append(errs, m.validateExecutorProviders()...)
	errs = append(errs, m.validateSourceIssueProviders()...)
	errs = append(errs, m.validateReferenceSources()...)
	errs = append(errs, m.validateAgentTools()...)
	errs = append(errs, m.validateDistribution()...)
	if len(m.Themes) > 0 && !m.IsThemeDistribution() {
		errs = append(errs, errors.New("themes require distribution.kind theme"))
	}
	return errors.Join(errs...)
}

var agentToolNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_]{0,31}$`)

func (m *Manifest) validateAgentTools() []error {
	if len(m.AgentTools) == 0 {
		return nil
	}
	var errs []error
	if !m.IsManaged() {
		errs = append(errs, errors.New("agent_tools require runtime.type binary"))
	}
	if len(m.AgentTools) > 16 {
		errs = append(errs, errors.New("agent_tools must declare at most 16 tools"))
	}
	seen := make(map[string]struct{}, len(m.AgentTools))
	for i, tool := range m.AgentTools {
		prefix := fmt.Sprintf("agent_tools[%d]", i)
		errs = append(errs, validateAgentTool(prefix, tool, seen)...)
	}
	if manifestDeclaresSurface(m.AgentTools, AgentToolSurfaceManaged) && !hasCapabilityResource(m.Capabilities.APIWrite, "managed_agent_tools") {
		errs = append(errs, errors.New("agent_tools using managed-conversation surface require capabilities.api_write: managed_agent_tools"))
	}
	return errs
}

func manifestDeclaresSurface(tools []AgentTool, surface string) bool {
	for _, tool := range tools {
		for _, declared := range tool.Surfaces {
			if declared == surface {
				return true
			}
		}
	}
	return false
}

func hasCapabilityResource(resources []string, wanted string) bool {
	for _, resource := range resources {
		if strings.TrimSpace(resource) == wanted {
			return true
		}
	}
	return false
}

func validateAgentTool(prefix string, tool AgentTool, seen map[string]struct{}) []error {
	var errs []error
	errs = append(errs, validateAgentToolIdentity(prefix, tool.Name, seen)...)
	if strings.TrimSpace(tool.Description) == "" || len(tool.Description) > 1024 {
		errs = append(errs, fmt.Errorf("%s.description must be 1-1024 bytes", prefix))
	}
	errs = append(errs, validateAgentToolSurfaces(prefix, tool.Surfaces)...)
	errs = append(errs, validateAgentToolInvocationScope(prefix, tool)...)
	errs = append(errs, validateAgentToolSchemas(prefix, tool)...)
	if tool.Annotations.ReadOnlyHint != nil && tool.Annotations.DestructiveHint != nil &&
		*tool.Annotations.ReadOnlyHint && *tool.Annotations.DestructiveHint {
		errs = append(errs, fmt.Errorf("%s.annotations cannot set both read_only_hint and destructive_hint", prefix))
	}
	return errs
}

func validateAgentToolInvocationScope(prefix string, tool AgentTool) []error {
	scope := tool.NormalizedInvocationScope()
	if scope != AgentToolInvocationScopeTask && scope != AgentToolInvocationScopeInstance &&
		scope != AgentToolInvocationScopeWorkspace {
		return []error{fmt.Errorf("%s.invocation_scope must be %q, %q, or %q",
			prefix, AgentToolInvocationScopeTask, AgentToolInvocationScopeInstance, AgentToolInvocationScopeWorkspace)}
	}
	switch scope {
	case AgentToolInvocationScopeTask:
		return validateTaskScopeSurfaces(prefix, tool.Surfaces)
	case AgentToolInvocationScopeInstance:
		return validateInstanceScopeReadOnly(prefix, tool)
	default:
		return validateWorkspaceScopeDeclaration(prefix, tool)
	}
}

// validateTaskScopeSurfaces rejects surfaces that can never bind a task.
func validateTaskScopeSurfaces(prefix string, surfaces []string) []error {
	if declaresCoordinatorSurface(surfaces) {
		return []error{fmt.Errorf("%s.surfaces requires invocation_scope: %s", prefix, AgentToolInvocationScopeInstance)}
	}
	if declaresExternalSurface(surfaces) {
		return []error{fmt.Errorf("%s.surfaces requires invocation_scope: %s or %s",
			prefix, AgentToolInvocationScopeInstance, AgentToolInvocationScopeWorkspace)}
	}
	return nil
}

// validateInstanceScopeReadOnly applies the read-only rule shared by the
// instance-only contexts.
func validateInstanceScopeReadOnly(prefix string, tool AgentTool) []error {
	if !declaresCoordinatorSurface(tool.Surfaces) && !declaresExternalSurface(tool.Surfaces) {
		return nil
	}
	if tool.Annotations.ReadOnlyHint == nil || !*tool.Annotations.ReadOnlyHint {
		return []error{fmt.Errorf("%s.surfaces requires annotations.read_only_hint: true", prefix)}
	}
	return nil
}

// validateWorkspaceScopeDeclaration restricts workspace reads to the surfaces
// that can supply a workspace and reserves the injected argument name.
func validateWorkspaceScopeDeclaration(prefix string, tool AgentTool) []error {
	var errs []error
	for _, surface := range tool.Surfaces {
		if surface == AgentToolSurfaceAutomation || surface == AgentToolSurfaceCoordinator ||
			surface == AgentToolSurfaceManaged {
			errs = append(errs, fmt.Errorf("%s.surfaces contains %q, which is not supported with invocation_scope: %s",
				prefix, surface, AgentToolInvocationScopeWorkspace))
		}
	}
	if declaresExternalSurface(tool.Surfaces) &&
		(tool.Annotations.ReadOnlyHint == nil || !*tool.Annotations.ReadOnlyHint) {
		errs = append(errs, fmt.Errorf("%s.surfaces requires annotations.read_only_hint: true", prefix))
	}
	if tool.InputSchema["type"] != executorSchemaTypeObject {
		errs = append(errs, fmt.Errorf("%s.input_schema must declare top-level type: object with invocation_scope: %s",
			prefix, AgentToolInvocationScopeWorkspace))
	}
	if properties, ok := tool.InputSchema["properties"].(map[string]any); ok {
		if _, reserved := properties[AgentToolWorkspaceArgument]; reserved {
			errs = append(errs, fmt.Errorf("%s.input_schema must not declare the reserved property %q",
				prefix, AgentToolWorkspaceArgument))
		}
	}
	return errs
}

func declaresCoordinatorSurface(surfaces []string) bool {
	for _, surface := range surfaces {
		if surface == AgentToolSurfaceCoordinator {
			return true
		}
	}
	return false
}

func declaresExternalSurface(surfaces []string) bool {
	for _, surface := range surfaces {
		if surface == AgentToolSurfaceExternal {
			return true
		}
	}
	return false
}

func validateAgentToolIdentity(prefix, name string, seen map[string]struct{}) []error {
	var errs []error
	if !agentToolNamePattern.MatchString(name) {
		errs = append(errs, fmt.Errorf("%s.name must match %s", prefix, agentToolNamePattern.String()))
	}
	if _, ok := seen[name]; ok {
		errs = append(errs, fmt.Errorf("%s.name duplicates %q", prefix, name))
	}
	seen[name] = struct{}{}
	return errs
}

func validateAgentToolSurfaces(prefix string, surfaces []string) []error {
	if len(surfaces) == 0 {
		return []error{fmt.Errorf("%s.surfaces must not be empty", prefix)}
	}
	var errs []error
	seen := map[string]struct{}{}
	for _, surface := range surfaces {
		if surface != AgentToolSurfaceKanban && surface != AgentToolSurfaceOffice &&
			surface != AgentToolSurfaceManaged && surface != AgentToolSurfaceAutomation &&
			surface != AgentToolSurfaceCoordinator && surface != AgentToolSurfaceExternal {
			errs = append(errs, fmt.Errorf("%s.surfaces contains unsupported surface %q", prefix, surface))
		}
		if _, ok := seen[surface]; ok {
			errs = append(errs, fmt.Errorf("%s.surfaces duplicates %q", prefix, surface))
		}
		seen[surface] = struct{}{}
	}
	return errs
}

func validateAgentToolSchemas(prefix string, tool AgentTool) []error {
	var errs []error
	if err := validateAgentToolSchema(prefix+".input_schema", tool.InputSchema); err != nil {
		errs = append(errs, err)
	}
	if len(tool.OutputSchema) > 0 {
		if err := validateAgentToolSchema(prefix+".output_schema", tool.OutputSchema); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

func validateAgentToolSchema(name string, schema map[string]any) error {
	if len(schema) == 0 {
		return fmt.Errorf("%s must be a non-empty object schema", name)
	}
	data, err := json.Marshal(schema)
	if err != nil {
		return fmt.Errorf("%s must be valid JSON: %w", name, err)
	}
	if len(data) > 64*1024 {
		return fmt.Errorf("%s must be at most 65536 bytes", name)
	}
	if _, err := toolschema.Compile(name, schema); err != nil {
		return fmt.Errorf("%s is invalid: %w", name, err)
	}
	return nil
}

// dotConfigSuffix mirrors store.dotConfigSuffix: an id ending in ".config"
// would make its "<id>.yml" record filename collide with FSStore's
// "<id>.config.yml" operator-config naming convention (store.isRecordFile),
// silently hiding the record from FSStore.List(). Rejected here too so
// registration fails fast instead of relying solely on the store-level
// guard.
const dotConfigSuffix = ".config"

// validateIdentity checks id pattern and api_version.
func (m *Manifest) validateIdentity() []error {
	var errs []error
	if !idPattern.MatchString(m.ID) {
		errs = append(errs, fmt.Errorf("invalid plugin id %q: must match %s", m.ID, idPattern.String()))
	} else if strings.HasSuffix(m.ID, dotConfigSuffix) {
		errs = append(errs, fmt.Errorf("invalid plugin id %q: must not end in %q", m.ID, dotConfigSuffix))
	}
	if m.APIVersion < LegacyAPIVersion || m.APIVersion > CurrentAPIVersion {
		errs = append(errs, fmt.Errorf(
			"unsupported api_version %d: supported versions are %d through %d",
			m.APIVersion, LegacyAPIVersion, CurrentAPIVersion,
		))
	}
	return errs
}

// validateVersion checks that version is a non-empty, path-safe single path
// segment: it is used as a filesystem directory name both at install time
// (pkgtar.extractPackage joins destRoot/<id>/<version>) and to resolve an
// already-installed plugin's data on disk, so an empty, "."/".."-only, or
// separator-containing value would either produce a confusing deep failure
// (securejoin does reject traversal, but only after a misleading top-level
// error) or silently collide with another version's directory.
func (m *Manifest) validateVersion() []error {
	v := m.Version
	if v == "" {
		return []error{errors.New("version must not be empty")}
	}
	if strings.TrimSpace(v) != v || strings.ContainsAny(v, " \t\n\r") {
		return []error{fmt.Errorf("version %q must not contain whitespace", v)}
	}
	if strings.ContainsAny(v, "/\\") {
		return []error{fmt.Errorf("version %q must be a single path segment (no \"/\" or \"\\\")", v)}
	}
	if v == "." || v == ".." {
		return []error{fmt.Errorf("version %q must not be %q or %q", v, ".", "..")}
	}
	return nil
}

// validateRuntimeType checks that runtime.type, when set, is the only
// currently supported value ("binary"). An empty runtime.type is valid: it
// means the manifest is legacy-remote (base_url/endpoints).
func (m *Manifest) validateRuntimeType() []error {
	if m.Runtime.Type != "" && m.Runtime.Type != runtimeTypeBinary {
		return []error{fmt.Errorf("runtime.type %q is invalid: only %q is supported", m.Runtime.Type, runtimeTypeBinary)}
	}
	return nil
}

// validateManagedRuntime checks the rules that apply to a runtime-managed
// manifest (runtime.type: binary): at least one executables entry, every
// entry a clean package-relative path, and base_url/endpoints absent since
// a managed plugin is spawned by kandev rather than registered remotely.
func (m *Manifest) validateManagedRuntime() []error {
	var errs []error
	if len(m.Runtime.Executables) == 0 {
		errs = append(errs, errors.New("runtime.executables must declare at least one entry when runtime.type is \"binary\""))
	}
	for platformKey, execPath := range m.Runtime.Executables {
		if err := validateRelativePackagePath(execPath); err != nil {
			errs = append(errs, fmt.Errorf("runtime.executables[%q]: %w", platformKey, err))
		}
	}
	if m.BaseURL != "" {
		errs = append(errs, errors.New("base_url must be empty for a runtime-managed plugin (runtime.type: binary)"))
	}
	if m.Endpoints != (Endpoints{}) {
		errs = append(errs, errors.New("endpoints must be empty for a runtime-managed plugin (runtime.type: binary)"))
	}
	return errs
}

// validateRelativePackagePath checks that p is a non-empty, clean,
// package-relative path: no leading "/" and no ".." segment.
func validateRelativePackagePath(p string) error {
	if p == "" {
		return errors.New("path must not be empty")
	}
	if path.IsAbs(p) {
		return fmt.Errorf("path %q must be relative", p)
	}
	cleaned := path.Clean(p)
	if cleaned != p || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return fmt.Errorf("path %q must be a clean relative path with no \"..\" segments", p)
	}
	return nil
}

// validateEndpoints checks base_url and the required endpoint paths.
func (m *Manifest) validateEndpoints() []error {
	// A static web-application-only package intentionally has no managed
	// backend and therefore no legacy base_url or endpoint contract.
	if m.HasWebApps() && m.BaseURL == "" && m.Endpoints == (Endpoints{}) {
		return nil
	}
	var errs []error
	if m.BaseURL == "" {
		errs = append(errs, errors.New("base_url is required"))
	}
	if m.Endpoints.Health == "" {
		errs = append(errs, errors.New("endpoints.health is required"))
	}
	if m.Endpoints.Events == "" {
		errs = append(errs, errors.New("endpoints.events is required"))
	}
	if m.Endpoints.Webhooks == "" {
		errs = append(errs, errors.New("endpoints.webhooks is required"))
	}
	return errs
}

var webAppKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

func (m *Manifest) validateWebApps() []error {
	if len(m.UI.WebApps) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(m.UI.WebApps))
	var errs []error
	for i, app := range m.UI.WebApps {
		prefix := fmt.Sprintf("ui.web_apps[%d]", i)
		if !webAppKeyPattern.MatchString(app.Key) {
			errs = append(errs, fmt.Errorf("%s.key %q must match %s", prefix, app.Key, webAppKeyPattern.String()))
		}
		if _, ok := seen[app.Key]; ok {
			errs = append(errs, fmt.Errorf("%s.key duplicates %q", prefix, app.Key))
		}
		seen[app.Key] = struct{}{}
		if strings.TrimSpace(app.Title) == "" || len(app.Title) > 200 {
			errs = append(errs, fmt.Errorf("%s.title must be 1-200 bytes", prefix))
		}
		if err := validateRelativePackagePath(app.Entry); err != nil {
			errs = append(errs, fmt.Errorf("%s.entry: %w", prefix, err))
		}
		if len(app.Placements) == 0 {
			errs = append(errs, fmt.Errorf("%s.placements must not be empty", prefix))
		}
		placementSeen := make(map[string]struct{}, len(app.Placements))
		for _, placement := range app.Placements {
			if placement != WebAppPlacementTask && placement != WebAppPlacementWorkspace {
				errs = append(errs, fmt.Errorf("%s.placements contains unsupported placement %q", prefix, placement))
			}
			if _, ok := placementSeen[placement]; ok {
				errs = append(errs, fmt.Errorf("%s.placements duplicates %q", prefix, placement))
			}
			placementSeen[placement] = struct{}{}
		}
		networkOrigins, originErrs := normalizeWebAppNetworkOrigins(prefix, app.NetworkOrigins)
		errs = append(errs, originErrs...)
		m.UI.WebApps[i].NetworkOrigins = networkOrigins
	}
	return errs
}

// normalizeWebAppNetworkOrigins validates the exact HTTPS origins that a
// packaged web application may request from its sandbox. The host later uses
// this canonical form for grants and CSP, so equivalent host casing cannot
// create two permission entries.
func normalizeWebAppNetworkOrigins(prefix string, origins []string) ([]string, []error) {
	if len(origins) == 0 {
		return nil, nil
	}
	result := make([]string, 0, len(origins))
	seen := make(map[string]struct{}, len(origins))
	var errs []error
	for i, raw := range origins {
		trimmed := strings.TrimSpace(raw)
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || strings.ContainsAny(parsed.Host, " \t\r\n") || parsed.Hostname() == "" {
			errs = append(errs, fmt.Errorf("%s.network_origins[%d] must be an exact HTTPS origin", prefix, i))
			continue
		}
		origin := parsed.Scheme + "://" + strings.ToLower(parsed.Host)
		if _, exists := seen[origin]; exists {
			errs = append(errs, fmt.Errorf("%s.network_origins duplicates %q", prefix, origin))
			continue
		}
		seen[origin] = struct{}{}
		result = append(result, origin)
	}
	return result, errs
}

// validateCategories checks each category against the known enum.
func (m *Manifest) validateCategories() []error {
	var errs []error
	for _, c := range m.Categories {
		if !validCategories[c] {
			errs = append(errs, fmt.Errorf("unknown category %q", c))
		}
	}
	return errs
}

// validateRepoURL checks that repo_url, when set, is an http(s) URL. It is
// surfaced as a clickable "Repo" link in the plugin UI, so a non-http(s)
// scheme (e.g. "javascript:") is rejected at registration rather than relying
// solely on the frontend href guard. An empty repo_url is valid (optional).
func (m *Manifest) validateRepoURL() []error {
	// Normalise in place so the stored/serialised value matches what was
	// validated (a manifest with surrounding whitespace would otherwise pass
	// the check but keep the spaces in the href).
	m.RepoURL = strings.TrimSpace(m.RepoURL)
	if m.RepoURL == "" {
		return nil
	}
	u := strings.ToLower(m.RepoURL)
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return []error{fmt.Errorf("repo_url %q must be an http(s) URL", m.RepoURL)}
	}
	return nil
}

// validateUIPages checks each declared UI page's surface against the known
// enum (settings | task-panel | main-nav).
func (m *Manifest) validateUIPages() []error {
	var errs []error
	for _, p := range m.UI.Pages {
		if !validUISurfaces[p.Surface] {
			errs = append(errs, fmt.Errorf("unknown ui surface %q for page %q", p.Surface, p.Key))
		}
	}
	return errs
}

// validateUIBundle checks that ui.bundle, if set, and every ui.styles entry
// are root-relative paths (start with "/"). ui.pages remain optional/valid
// on their own; a bundle-only manifest (no pages) is valid.
func (m *Manifest) validateUIBundle() []error {
	var errs []error
	if m.UI.Bundle != "" && !strings.HasPrefix(m.UI.Bundle, "/") {
		errs = append(errs, fmt.Errorf("ui.bundle %q must be a root-relative path (start with \"/\")", m.UI.Bundle))
	}
	for _, style := range m.UI.Styles {
		if !strings.HasPrefix(style, "/") {
			errs = append(errs, fmt.Errorf("ui.styles entry %q must be a root-relative path (start with \"/\")", style))
		}
	}
	return errs
}

// validateUIKeybindings checks each declared ui.keybindings entry: id is a
// non-empty slug unique within the plugin, description is non-empty, and
// default parses as a valid combo (see parseKeybindingCombo). Keybindings
// are optional, but when present they require ui.bundle — kandev dispatches
// the combo as an event the plugin's JS bundle handles, so a keybinding
// without a bundle can never do anything.
func (m *Manifest) validateUIKeybindings() []error {
	var errs []error
	if len(m.UI.Keybindings) > 0 && m.UI.Bundle == "" {
		errs = append(errs, errors.New("ui.keybindings requires ui.bundle to be set"))
	}
	seen := make(map[string]bool, len(m.UI.Keybindings))
	for _, kb := range m.UI.Keybindings {
		errs = append(errs, validateKeybindingID(kb.ID, seen)...)
		if strings.TrimSpace(kb.Description) == "" {
			errs = append(errs, fmt.Errorf("ui.keybindings[%q]: description must not be empty", kb.ID))
		}
		if err := parseKeybindingCombo(kb.Default); err != nil {
			errs = append(errs, fmt.Errorf("ui.keybindings[%q]: %w", kb.ID, err))
			continue
		}
		if kb.AllowInEditor && !comboHasNonShiftModifier(kb.Default) {
			errs = append(errs, fmt.Errorf(
				"ui.keybindings[%q]: allow_in_editor requires a ctrl/cmd/mod/alt modifier, otherwise the binding would swallow %q while the user is typing",
				kb.ID, kb.Default))
		}
	}
	return errs
}

// comboHasNonShiftModifier reports whether an already-parsed combo holds a
// modifier that makes it unreachable by ordinary typing. Shift alone does
// not count: shift+a is just a capital A.
func comboHasNonShiftModifier(combo string) bool {
	for _, raw := range strings.Split(combo, "+") {
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "mod", "ctrl", "cmd", "meta", "alt", "option":
			return true
		}
	}
	return false
}

// validateKeybindingID checks a single keybinding id against the slug
// pattern and records it in seen, reporting a duplicate-id error on repeat.
func validateKeybindingID(id string, seen map[string]bool) []error {
	var errs []error
	if !keybindingIDPattern.MatchString(id) {
		errs = append(errs, fmt.Errorf("invalid ui.keybindings id %q: must match %s", id, keybindingIDPattern.String()))
		return errs
	}
	if seen[id] {
		errs = append(errs, fmt.Errorf("duplicate ui.keybindings id %q", id))
		return errs
	}
	seen[id] = true
	return errs
}

// parseKeybindingCombo validates a keybinding combo string such as
// "mod+shift+k": tokens are split on "+", trimmed of surrounding whitespace,
// and lowercased. Every token but exactly one must be a recognized modifier
// (keybindingModifiers); the remaining single token must be a recognized key
// (keybindingKeys). It also rejects combos pairing the shift modifier with a
// key whose reported character shift would alter (see shiftAlteredKeys) since
// such a combo can never actually dispatch. It returns an error describing
// the first problem found; it does not return a normalized struct because
// validation is currently the only caller.
func parseKeybindingCombo(combo string) error {
	if strings.TrimSpace(combo) == "" {
		return errors.New("default combo must not be empty")
	}
	rawTokens := strings.Split(combo, "+")
	var keyToken string
	keyCount := 0
	hasShift := false
	for _, raw := range rawTokens {
		token := strings.ToLower(strings.TrimSpace(raw))
		if token == "" {
			return fmt.Errorf("default combo %q has an empty token", combo)
		}
		if keybindingModifiers[token] {
			if token == "shift" {
				hasShift = true
			}
			continue
		}
		if !keybindingKeys[token] {
			return fmt.Errorf("default combo %q: unknown token %q (not a recognized modifier or key)", combo, token)
		}
		keyToken = token
		keyCount++
	}
	if keyCount == 0 {
		return fmt.Errorf("default combo %q must include exactly one non-modifier key", combo)
	}
	if keyCount > 1 {
		return fmt.Errorf("default combo %q must include exactly one non-modifier key, found more than one (last: %q)", combo, keyToken)
	}
	if hasShift && shiftAlteredKeys[keyToken] {
		return fmt.Errorf("default combo %q: shift+%q is not supported because Shift changes the character reported for this key; remove shift or bind a different key", combo, keyToken)
	}
	return nil
}

func (m *Manifest) validateAuthContract() []error {
	if m.AuthContract == 0 {
		return nil
	}
	if m.AuthContract != AuthContractV2 {
		return []error{fmt.Errorf("auth_contract %d is unsupported; omit it for legacy auth or set %d", m.AuthContract, AuthContractV2)}
	}
	var errs []error
	if !m.Capabilities.Auth {
		errs = append(errs, fmt.Errorf("auth_contract %d requires capabilities.auth", AuthContractV2))
	}
	if !m.IsManaged() {
		errs = append(errs, fmt.Errorf("auth_contract %d requires runtime.type binary", AuthContractV2))
	}
	return errs
}

// validateWebhooks checks for duplicate webhook keys.
func (m *Manifest) validateWebhooks() []error {
	seen := make(map[string]bool, len(m.Webhooks))
	var errs []error
	for _, wh := range m.Webhooks {
		if access := wh.EffectiveAccess(m.APIVersion); access != WebhookAccessPublic && access != WebhookAccessAuthenticated {
			errs = append(errs, fmt.Errorf("webhook %q access %q is invalid", wh.Key, wh.Access))
		}
		if wh.MaxBodyBytes < 0 || wh.MaxBodyBytes > MaximumWebhookMaxBodyBytes {
			errs = append(errs, fmt.Errorf("webhook %q max_body_bytes must be between 1 and %d when set", wh.Key, MaximumWebhookMaxBodyBytes))
		}
		if wh.EffectiveAccess(m.APIVersion) == WebhookAccessPublic && wh.MaxBodyBytes > DefaultWebhookMaxBodyBytes {
			errs = append(errs, fmt.Errorf("webhook %q must use authenticated access when max_body_bytes exceeds %d", wh.Key, DefaultWebhookMaxBodyBytes))
		}
		if seen[wh.Key] {
			errs = append(errs, fmt.Errorf("duplicate webhook key %q", wh.Key))
			continue
		}
		seen[wh.Key] = true
	}
	return errs
}

func (m *Manifest) validateActions() []error {
	const minimumAdminActionKandevVersion = "0.91.1"
	minimum, validMinimum := NormalizeReleaseVersion(m.MinKandevVersion)
	adminAccessSupported := validMinimum && CompareVersions(minimum, minimumAdminActionKandevVersion) >= 0
	seen := make(map[string]bool, len(m.Actions))
	var errs []error
	for _, action := range m.Actions {
		if !actionKeyPattern.MatchString(action.Key) {
			errs = append(errs, fmt.Errorf("action key %q must match %s", action.Key, actionKeyPattern.String()))
		}
		if seen[action.Key] {
			errs = append(errs, fmt.Errorf("duplicate action key %q", action.Key))
			continue
		}
		seen[action.Key] = true
		if action.ResourceScope != ActionScopeWorkspace && action.ResourceScope != ActionScopeTask &&
			action.ResourceScope != ActionScopeRepository && action.ResourceScope != ActionScopeNotificationProvider {
			errs = append(errs, fmt.Errorf("action %q has invalid scope %q", action.Key, action.ResourceScope))
		}
		if access := action.EffectiveAccess(); access != ActionAccessAuthenticated && access != ActionAccessAdmin {
			errs = append(errs, fmt.Errorf("action %q has invalid access %q", action.Key, action.Access))
		} else if access == ActionAccessAdmin && !adminAccessSupported {
			errs = append(errs, fmt.Errorf(
				"action %q with admin access requires min_kandev_version >= %s",
				action.Key,
				minimumAdminActionKandevVersion,
			))
		}
		if action.MaxBodyBytes <= 0 || action.MaxBodyBytes > MaxActionBodyBytes {
			errs = append(errs, fmt.Errorf("action %q max_body_bytes must be between 1 and %d", action.Key, MaxActionBodyBytes))
		}
		if action.LiveUsageSource {
			errs = append(errs, m.validateLiveUsageAction(action)...)
		}
	}
	return errs
}

func (m *Manifest) validateLiveUsageAction(action Action) []error {
	if action.ResourceScope == ActionScopeTask && m.CanRead("session_usage") {
		return nil
	}
	return []error{fmt.Errorf("action %q live_usage_source requires task scope and api_read: session_usage", action.Key)}
}

func (m *Manifest) validateRepositoryProviders() []error {
	seen := make(map[string]bool, len(m.RepositoryProviders))
	var errs []error
	for _, provider := range m.RepositoryProviders {
		normalized := strings.ToLower(strings.TrimSpace(provider))
		if normalized == "" {
			errs = append(errs, fmt.Errorf("repository provider must not be empty"))
			continue
		}
		if strings.TrimSpace(provider) != provider {
			errs = append(errs, fmt.Errorf("repository provider %q must not contain surrounding whitespace", provider))
			continue
		}
		if provider != normalized || !idPattern.MatchString(provider) {
			errs = append(errs, fmt.Errorf(
				"repository provider %q must be a lowercase identifier matching %s",
				provider, idPattern.String(),
			))
			continue
		}
		if seen[normalized] {
			errs = append(errs, fmt.Errorf("duplicate repository provider %q", provider))
			continue
		}
		seen[normalized] = true
	}
	return errs
}

func (m *Manifest) validateReferenceSources() []error {
	seenSources := make(map[string]bool, len(m.ReferenceSources))
	seenProviderKinds := make(map[string]bool, len(m.ReferenceSources))
	var errs []error
	for _, source := range m.ReferenceSources {
		if !referenceIdentityPattern.MatchString(source.Source) ||
			!referenceIdentityPattern.MatchString(source.Provider) ||
			!referenceIdentityPattern.MatchString(source.Kind) {
			errs = append(errs, fmt.Errorf(
				"reference source %q must use lowercase source, provider, and kind identifiers matching %s",
				source.Source, referenceIdentityPattern.String(),
			))
			continue
		}
		if !validReferenceLabel(source.DisplayName) || !validReferenceLabel(source.KindLabel) {
			errs = append(errs, fmt.Errorf(
				"reference source %q display_name and kind_label must be non-empty valid UTF-8 labels of at most 100 characters",
				source.Source,
			))
			continue
		}
		if seenSources[source.Source] {
			errs = append(errs, fmt.Errorf("duplicate reference source %q", source.Source))
			continue
		}
		providerKind := source.Provider + "\x00" + source.Kind
		if seenProviderKinds[providerKind] {
			errs = append(errs, fmt.Errorf("duplicate reference provider and kind %q/%q", source.Provider, source.Kind))
			continue
		}
		seenSources[source.Source] = true
		seenProviderKinds[providerKind] = true
	}
	return errs
}

func validReferenceLabel(label string) bool {
	return strings.TrimSpace(label) == label && label != "" && utf8.ValidString(label) && utf8.RuneCountInString(label) <= 100
}
