package process

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
	llmproxyserver "github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/common/acpprovider"
)

const (
	llmProxyNonceEnv          = "KANDEV_LLM_PROXY_NONCE"
	llmProxyOpenAIProvider    = "openai"
	llmProxyAnthropicProvider = "anthropic"
	llmProxyDirName           = "llm-proxy"

	codexGatewayMethodID = "gateway"
	codexGatewayName     = "Kandev"
)

// prepareLLMProxyAdapter mints the per-process nonce and renders the typed
// provider adapter for the concrete agent before the ACP adapter is built.
// The generic proxy environment is replaced for typed adapters with only the
// values that adapter needs.
func (m *Manager) prepareLLMProxyAdapter() error {
	if m.cfg.LLMProxy == nil {
		m.llmProxyMu.Lock()
		m.llmProxyEnv = nil
		m.llmProxyMu.Unlock()
		return nil
	}
	if err := m.attachLLMProxyEnvironment(); err != nil {
		return err
	}
	if m.cfg.LLMProxy.Adapter == "" {
		// Existing Core callers carry an untyped intent and consume the generic
		// endpoint/nonce environment. Keep that contract unchanged.
		return nil
	}
	m.llmProxyMu.Lock()
	endpoint := envEntryValue(m.llmProxyEnv, llmproxyserver.EnvBaseURL)
	nonce := m.llmProxyPendingNonce
	m.llmProxyMu.Unlock()
	return m.prepareTypedLLMProxyAdapter(endpoint, nonce)
}

func (m *Manager) prepareTypedLLMProxyAdapter(endpoint, nonce string) error {
	if endpoint == "" || nonce == "" {
		return errors.New("llm proxy process generation is unavailable")
	}
	adapterID, err := m.llmProxyAdapterID()
	if err != nil {
		return err
	}
	m.cfg.LLMProxy.Adapter = adapterID
	if err := m.validateProxyAdapterConfiguration(adapterID); err != nil {
		return err
	}
	ompStateDir, ompStateDirPresent := processEnvEntry(m.cfg.AgentEnv, "PI_CODING_AGENT_DIR")
	m.llmProxyMu.Lock()
	if ompStateDirPresent {
		m.llmProxyOMPStateDir = strings.TrimSpace(ompStateDir)
	}
	ompStateDir = m.llmProxyOMPStateDir
	m.llmProxyMu.Unlock()
	m.stripLLMProxyInheritedEnv(m.cfg.AgentType)
	m.llmProxyMu.Lock()
	m.llmProxyEnv = removeEnvKeys(m.llmProxyEnv, []string{
		llmproxyserver.EnvBaseURL, llmproxyserver.EnvToken,
	})
	m.llmProxyEnv = upsertEnvValue(m.llmProxyEnv, "NO_PROXY", mergeNoProxy(m.cfg.AgentEnv))
	m.llmProxyEnv = upsertEnvValue(m.llmProxyEnv, "no_proxy", mergeNoProxy(m.cfg.AgentEnv))
	m.llmProxyMu.Unlock()

	switch adapterID {
	case llmproxy.AdapterCodexACP:
		// The ACP gateway metadata carries the nonce. Do not expose it as an
		// environment variable: the bundled Codex shell snapshot copies the
		// environment into CODEX_HOME and would persist the credential there.
		return m.prepareCodexACPProxy(endpoint, nonce)
	case llmproxy.AdapterCodexAppServe:
		return m.prepareCodexAppServerProxy(endpoint, nonce)
	case llmproxy.AdapterClaude:
		return m.prepareClaudeProxy(endpoint, nonce)
	case llmproxy.AdapterOpenCode:
		m.exposeLLMProxyNonceEnvironment(nonce)
		return m.prepareOpenCodeProxy(endpoint, nonce)
	case llmproxy.AdapterOMP:
		m.exposeLLMProxyNonceEnvironment(nonce)
		return m.prepareOMPProxy(endpoint, nonce, ompStateDir)
	default:
		return fmt.Errorf("unsupported llm proxy adapter %q", adapterID)
	}
}

// exposeLLMProxyNonceEnvironment adds the nonce env reference for adapters
// whose provider configuration expands it at runtime. Adapters that receive
// the nonce over ACP metadata or another single-purpose env var must not
// expose it broadly enough for native diagnostics to persist it.
func (m *Manager) exposeLLMProxyNonceEnvironment(nonce string) {
	m.llmProxyMu.Lock()
	defer m.llmProxyMu.Unlock()
	m.llmProxyEnv = upsertEnvValue(m.llmProxyEnv, llmProxyNonceEnv, nonce)
}

func (m *Manager) validateProxyAdapterConfiguration(adapterID llmproxy.AdapterID) error {
	if adapterID == llmproxy.AdapterOpenCode {
		// Inline content is replaced by the proxy-owned provider layer and then
		// composed with the integration plugin. A file path or project config
		// is an independent provider source and is rejected.
		if processEnvValue(m.cfg.AgentEnv, "OPENCODE_CONFIG") != "" {
			return errors.New("opencode proxy launch conflicts with an inherited file configuration")
		}
		if m.openCodeProjectConfigConflict() {
			return errors.New("opencode proxy launch conflicts with project provider configuration")
		}
	}
	if adapterID == llmproxy.AdapterCodexACP ||
		adapterID == llmproxy.AdapterCodexAppServe ||
		adapterID == llmproxy.AdapterOMP {
		if openAIProxySlotRouteCount(m.cfg.LLMProxy) > 1 {
			return errors.New("llm proxy intent selects more than one openai route")
		}
	}
	spec := agents.ProxyAdapterSpecForID(m.cfg.AgentType)
	if spec == nil {
		return nil
	}
	for _, route := range m.cfg.LLMProxy.Routes {
		if !agents.ProxyAdapterSupportsRoute(spec, route.ID) {
			return fmt.Errorf("route %q is not supported by the %s adapter", route.ID, adapterID)
		}
	}
	return nil
}

func (m *Manager) llmProxyAdapterID() (llmproxy.AdapterID, error) {
	agentType := strings.TrimSpace(m.cfg.AgentType)
	spec := agents.ProxyAdapterSpecForID(agentType)
	intent := m.cfg.LLMProxy
	if spec == nil {
		if intent != nil && intent.Adapter != "" {
			return "", fmt.Errorf("llm proxy adapter %q is not available for agent %q", intent.Adapter, agentType)
		}
		return "", fmt.Errorf("agent %q has no qualified llm proxy adapter", agentType)
	}
	if intent != nil && intent.Adapter != "" && intent.Adapter != spec.ID {
		return "", fmt.Errorf("llm proxy adapter %q does not match agent %q", intent.Adapter, agentType)
	}
	return spec.ID, nil
}

func (m *Manager) prepareCodexACPProxy(endpoint, nonce string) error {
	if err := m.prepareCodexProxyDiagnosticsConfig(); err != nil {
		return err
	}
	base, err := m.llmProxyEndpointFor(endpoint, llmProxyGatewayRoute(m.cfg.LLMProxy, "/openai"))
	if err != nil {
		return err
	}
	m.cfg.ProviderGatewayAuth = &acpprovider.GatewayAuth{
		MethodID: codexGatewayMethodID,
		Meta: map[string]any{"gateway": map[string]any{
			"baseUrl":      base,
			"providerName": codexGatewayName,
			"headers":      map[string]any{"Authorization": "Bearer " + nonce},
		}},
	}
	return nil
}

func codexProxyShellExcludes(current any) []string {
	exclude := make([]string, 0, 12)
	switch values := current.(type) {
	case []interface{}:
		for _, item := range values {
			if text, ok := item.(string); ok {
				exclude = append(exclude, text)
			}
		}
	case []string:
		exclude = append(exclude, values...)
	}
	exclude = append(exclude, agents.CodexProxyShellEnvironmentExcludes()...)
	return uniqueStrings(exclude)
}

// prepareCodexProxyDiagnosticsConfig keeps the gateway header variables that
// the ACP bridge injects out of Codex shell snapshots. The bridge exports the
// Authorization value as CODEX_ACP_PROVIDER_HEADER_*, and Codex snapshots the
// environment into CODEX_HOME unless its shell policy excludes them.
func (m *Manager) prepareCodexProxyDiagnosticsConfig() error {
	home := strings.TrimSpace(processEnvValue(m.cfg.AgentEnv, "CODEX_HOME"))
	if home == "" {
		root := strings.TrimSpace(processEnvValue(m.cfg.AgentEnv, "HOME"))
		if root == "" {
			root = strings.TrimSpace(m.cfg.HomeDir)
		}
		if root == "" {
			return nil
		}
		home = filepath.Join(root, ".codex")
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("create codex home for proxy diagnostics policy: %w", err)
	}
	target := filepath.Join(home, "config.toml")
	values := map[string]interface{}{}
	if data, err := os.ReadFile(target); err == nil {
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := toml.Unmarshal(data, &values); err != nil {
				return fmt.Errorf("parse Codex config.toml for proxy diagnostics policy: %w", err)
			}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("read Codex config.toml for proxy diagnostics policy: %w", err)
	}
	policy, _ := values["shell_environment_policy"].(map[string]interface{})
	if policy == nil {
		policy = map[string]interface{}{}
	}
	policy["exclude"] = codexProxyShellExcludes(policy["exclude"])
	values["shell_environment_policy"] = policy
	encoded, err := toml.Marshal(values)
	if err != nil {
		return fmt.Errorf("encode Codex proxy diagnostics policy: %w", err)
	}
	if err := writeLLMProxyFile(target, encoded); err != nil {
		return err
	}
	return nil
}

func (m *Manager) prepareCodexAppServerProxy(endpoint, nonce string) error {
	base, err := m.llmProxyEndpointFor(endpoint, llmProxyGatewayRoute(m.cfg.LLMProxy, "/openai"))
	if err != nil {
		return err
	}
	m.setLLMProxyAdapterEnv(map[string]string{
		"OPENAI_BASE_URL": base,
		"OPENAI_API_KEY":  nonce,
	})
	return nil
}

func (m *Manager) prepareClaudeProxy(endpoint, nonce string) error {
	base, err := m.llmProxyEndpointFor(endpoint, "/anthropic")
	if err != nil {
		return err
	}
	m.setLLMProxyAdapterEnv(map[string]string{
		"ANTHROPIC_BASE_URL":   base,
		"ANTHROPIC_AUTH_TOKEN": nonce,
	})
	return nil
}

func (m *Manager) prepareOpenCodeProxy(endpoint, nonce string) error {
	dir, err := m.newLLMProxyDir("opencode")
	if err != nil {
		return err
	}
	family := m.openCodeProxyFamily()
	config := map[string]any{"autoupdate": false}
	providers := map[string]any{}
	enabled := make([]string, 0, len(m.cfg.LLMProxy.Routes))
	for _, route := range m.cfg.LLMProxy.Routes {
		providerID, path, ok := openCodeProxyProvider(route.ID)
		if !ok {
			return fmt.Errorf("route %q is not supported by the opencode adapter", route.ID)
		}
		base, joinErr := m.llmProxyEndpointFor(endpoint, path)
		if joinErr != nil {
			return joinErr
		}
		enabled = append(enabled, providerID)
		if family == "v2" {
			providers[providerID] = map[string]any{
				"settings": map[string]any{
					"baseURL": base,
					"apiKey":  "{env:" + llmProxyNonceEnv + "}",
				},
			}
			continue
		}
		providers[providerID] = map[string]any{
			"options": map[string]any{
				"baseURL": base,
				"apiKey":  "{env:" + llmProxyNonceEnv + "}",
			},
		}
	}
	config["enabled_providers"] = enabled
	if family == "v2" {
		config["providers"] = providers
		config["provider"] = map[string]any{"use": enabled}
	} else {
		config["provider"] = providers
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return fmt.Errorf("encode opencode proxy config: %w", err)
	}
	path := filepath.Join(dir, "opencode.json")
	if err := writeLLMProxyFile(path, encoded); err != nil {
		return err
	}
	m.cfg.AgentEnv = upsertEnvValue(m.cfg.AgentEnv, "OPENCODE_CONFIG_CONTENT", string(encoded))
	m.setLLMProxyAdapterEnv(map[string]string{
		"OPENCODE_CONFIG": path,
	})
	return nil
}

func (m *Manager) prepareOMPProxy(endpoint, nonce, stateDir string) error {
	home := strings.TrimSpace(processEnvValue(m.cfg.AgentEnv, "HOME"))
	if home == "" {
		home = strings.TrimSpace(m.cfg.HomeDir)
	}
	if home == "" {
		return errors.New("omp proxy launch requires a child home directory")
	}
	// OMP treats PI_CONFIG_DIR as a home-relative config-root name and loads
	// models from getAgentDir()/models.yml, one level below that root.
	suffix, err := randomLLMProxySuffix()
	if err != nil {
		return fmt.Errorf("generate omp proxy config name: %w", err)
	}
	configName := ".kandev-llm-proxy-" + suffix
	configRoot := filepath.Join(home, configName)
	agentDir := filepath.Join(configRoot, "agent")
	if err := os.MkdirAll(agentDir, 0o700); err != nil {
		return fmt.Errorf("create omp proxy config directory: %w", err)
	}
	m.trackLLMProxyDir(configRoot)
	var builder strings.Builder
	builder.WriteString("providers:\n")
	for _, route := range m.cfg.LLMProxy.Routes {
		provider, path, ok := ompProxyProvider(route.ID)
		if !ok {
			return fmt.Errorf("route %q is not supported by the omp adapter", route.ID)
		}
		base, joinErr := m.llmProxyEndpointFor(endpoint, path)
		if joinErr != nil {
			return joinErr
		}
		fmt.Fprintf(&builder, "  %s:\n    baseUrl: %q\n    apiKey: %s\n", provider, base, llmProxyNonceEnv)
	}
	if err := writeLLMProxyFile(filepath.Join(agentDir, "models.yml"), []byte(builder.String())); err != nil {
		return err
	}
	env := map[string]string{"PI_CONFIG_DIR": configName}
	if stateDir != "" {
		// OMP resolves sessions below XDG_DATA_HOME. The config/models file
		// stays in the ephemeral config root; native session data uses the
		// managed state root's parent.
		xdgData := filepath.Dir(stateDir)
		if err := os.MkdirAll(filepath.Join(xdgData, "omp"), 0o700); err != nil {
			return fmt.Errorf("create omp proxy data directory: %w", err)
		}
		env["XDG_DATA_HOME"] = xdgData
	}
	m.setLLMProxyAdapterEnv(env)
	return nil
}

func (m *Manager) llmProxyEndpointFor(endpoint, routePath string) (string, error) {
	routePath = "/" + strings.Trim(routePath, "/")
	if llmproxy.ValidateRouteID(routePath) != nil {
		return "", fmt.Errorf("invalid llm proxy route %q", routePath)
	}
	return strings.TrimSuffix(endpoint, "/") + routePath, nil
}

// stripLLMProxyInheritedEnv removes provider selectors and credentials from
// the shared child environment before the adapter injects its local values.
// The tracker snapshot is cleaned too so shell and Git helpers never see them.
func (m *Manager) stripLLMProxyInheritedEnv(agentType string) {
	spec := agents.ProxyAdapterSpecForID(agentType)
	keys := []string{
		llmproxyserver.EnvBaseURL, llmproxyserver.EnvToken, llmProxyNonceEnv,
		"OPENAI_API_KEY", "CODEX_API_KEY", "OPENAI_BASE_URL",
		"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL",
		"CLAUDE_CODE_OAUTH_TOKEN",
		"OPENCODE_CONFIG", "OPENCODE_CONFIG_CONTENT",
		"PI_CONFIG_DIR", "PI_PROFILE", "OMP_PROFILE",
	}
	if agentType == "omp-acp" {
		keys = append(keys, "XDG_DATA_HOME", "PI_CODING_AGENT_DIR")
	}
	if spec != nil {
		keys = append(keys, spec.CredentialEnvKeys...)
		keys = append(keys, spec.BaseURLEnvKeys...)
		if spec.BinaryOverrideEnvVar != "" {
			keys = append(keys, spec.BinaryOverrideEnvVar)
		}
	}
	detached := append([]string(nil), m.cfg.AgentEnv...)
	m.cfg.AgentEnv = removeEnvKeys(detached, keys)
	// The proxy-owned OpenCode config is child configuration, not an ambient
	// provider value; keeping it out of StripEnv lets the normal plugin layer
	// compose onto it and lets subprocesses receive the selected providers.
	m.cfg.StripEnv = mergeEnvKeyList(m.cfg.StripEnv,
		excludeEnvKeyList(keys, "OPENCODE_CONFIG", "OPENCODE_CONFIG_CONTENT"))
	if m.processRunner != nil {
		m.processRunner.SetStripEnv(m.cfg.StripEnv)
	}
	m.setTrackerGitEnvironment(m.cfg.AgentEnv)
}

func excludeEnvKeyList(keys []string, excluded ...string) []string {
	drop := make(map[string]struct{}, len(excluded))
	for _, key := range excluded {
		drop[key] = struct{}{}
	}
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, skip := drop[key]; skip {
			continue
		}
		out = append(out, key)
	}
	return out
}

func mergeEnvKeyList(current, additional []string) []string {
	seen := make(map[string]struct{}, len(current)+len(additional))
	result := make([]string, 0, len(current)+len(additional))
	for _, key := range append(append([]string(nil), current...), additional...) {
		if key == "" {
			continue
		}
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, key)
	}
	return result
}

func removeEnvKeys(env []string, keys []string) []string {
	if len(env) == 0 || len(keys) == 0 {
		return env
	}
	remove := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		remove[key] = struct{}{}
	}
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key := entry
		if index := strings.IndexByte(entry, '='); index >= 0 {
			key = entry[:index]
		}
		if _, drop := remove[key]; drop {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func (m *Manager) setLLMProxyAdapterEnv(values map[string]string) {
	m.llmProxyMu.Lock()
	defer m.llmProxyMu.Unlock()
	for key, value := range values {
		m.llmProxyEnv = upsertEnvValue(m.llmProxyEnv, key, value)
	}
}

func (m *Manager) newLLMProxyDir(name string) (string, error) {
	root := strings.TrimSpace(m.cfg.HomeDir)
	if root == "" {
		root = os.TempDir()
	}
	m.llmProxyMu.Lock()
	nonce := m.llmProxyPendingNonce
	m.llmProxyMu.Unlock()
	suffix, err := randomLLMProxySuffix()
	if err != nil {
		return "", fmt.Errorf("generate llm proxy adapter directory name: %w", err)
	}
	dir := filepath.Join(root, llmProxyDirName, name+"-"+suffix)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create llm proxy adapter directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", fmt.Errorf("secure llm proxy adapter directory: %w", err)
	}
	m.llmProxyMu.Lock()
	if m.llmProxyDirs == nil {
		m.llmProxyDirs = map[string][]string{}
	}
	m.llmProxyDirs[nonce] = append(m.llmProxyDirs[nonce], dir)
	m.llmProxyMu.Unlock()
	return dir, nil
}

func (m *Manager) trackLLMProxyDir(dir string) {
	if dir == "" {
		return
	}
	m.llmProxyMu.Lock()
	defer m.llmProxyMu.Unlock()
	nonce := m.llmProxyPendingNonce
	if nonce == "" {
		return
	}
	if m.llmProxyDirs == nil {
		m.llmProxyDirs = map[string][]string{}
	}
	m.llmProxyDirs[nonce] = append(m.llmProxyDirs[nonce], dir)
}

func (m *Manager) cleanupLLMProxyDirs(nonce string) {
	if nonce == "" {
		return
	}
	m.llmProxyMu.Lock()
	dirs := m.llmProxyDirs[nonce]
	delete(m.llmProxyDirs, nonce)
	m.llmProxyMu.Unlock()
	for _, dir := range dirs {
		_ = os.RemoveAll(dir)
	}
}

func writeLLMProxyFile(path string, data []byte) error {
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write llm proxy adapter file: %w", err)
	}
	return os.Chmod(path, 0o600)
}

func openCodeProxyProvider(routeID string) (family, path string, ok bool) {
	switch routeID {
	case "/opencode/openai":
		return llmProxyOpenAIProvider, routeID, true
	case "/opencode/anthropic":
		return llmProxyAnthropicProvider, routeID, true
	default:
		return "", "", false
	}
}

func ompProxyProvider(routeID string) (provider, path string, ok bool) {
	switch routeID {
	case "/openai":
		return llmProxyOpenAIProvider, routeID, true
	case "/anthropic":
		return llmProxyAnthropicProvider, routeID, true
	default:
		if strings.HasPrefix(routeID, "/gateway/") {
			return llmProxyOpenAIProvider, routeID, true
		}
		return "", "", false
	}
}

func (m *Manager) openCodeProjectConfigConflict() bool {
	if strings.TrimSpace(m.cfg.WorkDir) == "" {
		return false
	}
	for _, relative := range []string{
		"opencode.json", "opencode.jsonc",
		filepath.Join(".opencode", "opencode.json"), filepath.Join(".opencode", "opencode.jsonc"),
	} {
		if info, err := os.Stat(filepath.Join(m.cfg.WorkDir, relative)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func (m *Manager) openCodeProxyFamily() string {
	if m.cfg.OpenCodeRuntime.Family != "" {
		return string(m.cfg.OpenCodeRuntime.Family)
	}
	if m.cfg.OpenCodePluginRuntime != nil && m.cfg.OpenCodePluginRuntime.Family != "" {
		return m.cfg.OpenCodePluginRuntime.Family
	}
	return "v1"
}

func llmProxyGatewayRoute(intent *llmproxy.Intent, fallback string) string {
	if intent == nil {
		return fallback
	}
	for _, route := range intent.Routes {
		if strings.HasPrefix(route.ID, "/gateway/") {
			return route.ID
		}
	}
	return fallback
}

// openAIProxySlotRouteCount counts routes that render into the adapter's single
// OpenAI provider slot. Codex and OMP map both /openai and /gateway/* there.
func openAIProxySlotRouteCount(intent *llmproxy.Intent) int {
	if intent == nil {
		return 0
	}
	count := 0
	for _, route := range intent.Routes {
		if route.ID == "/openai" || strings.HasPrefix(route.ID, "/gateway/") {
			count++
		}
	}
	return count
}

func envEntryValue(env []string, key string) string {
	return processEnvValue(env, key)
}

func mergeNoProxy(agentEnv []string) string {
	existing := processEnvValue(agentEnv, "NO_PROXY")
	if existing == "" {
		existing = processEnvValue(agentEnv, "no_proxy")
	}
	values := []string{"127.0.0.1", "localhost", "::1"}
	if strings.TrimSpace(existing) != "" {
		values = append(values, existing)
	}
	return strings.Join(values, ",")
}

// randomLLMProxySuffix gives each proxy overlay an independently random name.
// Native diagnostics must not learn any prefix of the process nonce from a
// persisted path.
func randomLLMProxySuffix() (string, error) {
	value := make([]byte, 8)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
