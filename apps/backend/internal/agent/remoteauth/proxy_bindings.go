package remoteauth

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
	"github.com/kdlbs/kandev/apps/backend/internal/executors/authmode"
)

// LLMProxyBindingsConfigKey is the executor profile config key that selects
// managed proxy credentials per concrete agent.
const LLMProxyBindingsConfigKey = "llm_proxy_bindings"

// ErrLLMProxyBindingConfig marks a rejected llm_proxy_bindings configuration.
// Its text is bounded and safe to show to the operator.
var ErrLLMProxyBindingConfig = errors.New("invalid llm proxy binding configuration")

// Proxy binding parser limits are exposed so Settings discovery can present
// the same bounds the profile API enforces.
const (
	MaxProxyBindingsBytes      = 8192
	MaxProxyBindingAgents      = 16
	MaxProxyBindingCredentials = 16
)

const maxProxyBindingAgentIDBytes = 64

// ProxyBinding is one agent's selected proxy credential delivery.
type ProxyBinding struct {
	Mode        llmproxy.Mode
	Credentials []ProxyCredential
}

// ProxyCredential selects one route and credential source.
type ProxyCredential struct {
	RouteID     string
	AuthKind    llmproxy.AuthKind
	SecretID    string
	HandleID    string
	WorkspaceID string
}

// HasHandle reports whether any reference uses a protected handle.
func (b ProxyBinding) HasHandle() bool {
	for _, credential := range b.Credentials {
		if strings.TrimSpace(credential.HandleID) != "" {
			return true
		}
	}
	return false
}

type proxyBindingsDocument map[string]proxyBindingDocument

type proxyBindingDocument struct {
	Mode        string                   `json:"mode,omitempty"`
	Credentials []proxyCredentialBinding `json:"credentials"`
}

type proxyCredentialBinding struct {
	RouteID     string `json:"route_id"`
	AuthKind    string `json:"auth_kind,omitempty"`
	SecretID    string `json:"secret_id,omitempty"`
	HandleID    string `json:"handle_id,omitempty"`
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// ProxyBindingsFromConfig parses the additive profile selection. An absent or
// empty value yields no bindings. Unknown fields, modes, routes, and duplicate
// selections are rejected.
func ProxyBindingsFromConfig(config map[string]string) (map[string]ProxyBinding, error) {
	raw := strings.TrimSpace(config[LLMProxyBindingsConfigKey])
	if raw == "" || raw == "{}" {
		return nil, nil
	}
	if len(raw) > MaxProxyBindingsBytes {
		return nil, fmt.Errorf("%w: %s is too large", ErrLLMProxyBindingConfig, LLMProxyBindingsConfigKey)
	}
	if err := validateProxyBindingsDocument(raw); err != nil {
		return nil, err
	}
	var document proxyBindingsDocument
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("%w: %s is not a valid JSON object", ErrLLMProxyBindingConfig, LLMProxyBindingsConfigKey)
	}
	if len(document) > MaxProxyBindingAgents {
		return nil, fmt.Errorf("%w: %s declares too many agents", ErrLLMProxyBindingConfig, LLMProxyBindingsConfigKey)
	}
	return bindProxyBindings(document)
}

// errDuplicateProxyBindingKey marks a JSON object with repeated keys. Go's
// decoder keeps the last value silently, so the raw document is scanned first.
var errDuplicateProxyBindingKey = errors.New("duplicate JSON object key")

func validateProxyBindingsDocument(raw string) error {
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	if err := scanProxyBindingJSON(decoder); err != nil {
		if errors.Is(err, errDuplicateProxyBindingKey) {
			return fmt.Errorf("%w: %s contains duplicate object keys", ErrLLMProxyBindingConfig, LLMProxyBindingsConfigKey)
		}
		return fmt.Errorf("%w: %s is not a valid JSON object", ErrLLMProxyBindingConfig, LLMProxyBindingsConfigKey)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("%w: %s has trailing content", ErrLLMProxyBindingConfig, LLMProxyBindingsConfigKey)
	}
	return nil
}

func scanProxyBindingJSON(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		return scanProxyBindingObject(decoder)
	case '[':
		return scanProxyBindingArray(decoder)
	default:
		return errors.New("unexpected JSON delimiter")
	}
}

func scanProxyBindingObject(decoder *json.Decoder) error {
	seen := make(map[string]struct{})
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := keyToken.(string)
		if !ok {
			return errors.New("JSON object key is not a string")
		}
		if _, exists := seen[key]; exists {
			return errDuplicateProxyBindingKey
		}
		seen[key] = struct{}{}
		if err := scanProxyBindingJSON(decoder); err != nil {
			return err
		}
	}
	_, err := decoder.Token()
	return err
}

func scanProxyBindingArray(decoder *json.Decoder) error {
	for decoder.More() {
		if err := scanProxyBindingJSON(decoder); err != nil {
			return err
		}
	}
	_, err := decoder.Token()
	return err
}

func bindProxyBindings(document proxyBindingsDocument) (map[string]ProxyBinding, error) {
	bindings := make(map[string]ProxyBinding, len(document))
	for rawAgentID, entry := range document {
		agentID := strings.TrimSpace(rawAgentID)
		binding, err := parseProxyBinding(agentID, entry)
		if err != nil {
			return nil, err
		}
		if _, exists := bindings[agentID]; exists {
			return nil, fmt.Errorf("%w: agent %q is selected more than once",
				ErrLLMProxyBindingConfig, agentID)
		}
		bindings[agentID] = binding
	}
	return bindings, nil
}

func parseProxyBinding(agentID string, entry proxyBindingDocument) (ProxyBinding, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" || len(agentID) > maxProxyBindingAgentIDBytes {
		return ProxyBinding{}, fmt.Errorf("%w: agent id is invalid", ErrLLMProxyBindingConfig)
	}
	if len(entry.Credentials) == 0 {
		return ProxyBinding{}, fmt.Errorf("%w: agent %q declares no credentials", ErrLLMProxyBindingConfig, agentID)
	}
	if len(entry.Credentials) > MaxProxyBindingCredentials {
		return ProxyBinding{}, fmt.Errorf("%w: agent %q declares too many credentials", ErrLLMProxyBindingConfig, agentID)
	}
	mode := llmproxy.Mode(strings.TrimSpace(entry.Mode))
	if mode == "" {
		mode = llmproxy.ModeA1Static
	}
	if mode != llmproxy.ModeA1Static && mode != llmproxy.ModeA2 {
		return ProxyBinding{}, fmt.Errorf("%w: agent %q uses an unsupported mode", ErrLLMProxyBindingConfig, agentID)
	}
	credentials, err := parseProxyBindingCredentials(agentID, entry.Credentials)
	if err != nil {
		return ProxyBinding{}, err
	}
	binding := ProxyBinding{Mode: mode, Credentials: credentials}
	if err := validateProxyBindingHandles(agentID, mode, credentials); err != nil {
		return ProxyBinding{}, err
	}
	return binding, nil
}

func parseProxyBindingCredentials(agentID string, rawCredentials []proxyCredentialBinding) ([]ProxyCredential, error) {
	seenRoutes := make(map[string]struct{}, len(rawCredentials))
	credentials := make([]ProxyCredential, 0, len(rawCredentials))
	for _, raw := range rawCredentials {
		credential, err := parseProxyCredential(agentID, raw)
		if err != nil {
			return nil, err
		}
		if err := llmproxy.ValidateRouteID(credential.RouteID); err != nil {
			return nil, fmt.Errorf("%w: agent %q selects an unregistered route", ErrLLMProxyBindingConfig, agentID)
		}
		if _, exists := seenRoutes[credential.RouteID]; exists {
			return nil, fmt.Errorf("%w: agent %q selects route %q more than once",
				ErrLLMProxyBindingConfig, agentID, credential.RouteID)
		}
		seenRoutes[credential.RouteID] = struct{}{}
		credentials = append(credentials, credential)
	}
	return credentials, nil
}

func validateProxyBindingHandles(agentID string, mode llmproxy.Mode, credentials []ProxyCredential) error {
	hasHandle := false
	for _, credential := range credentials {
		if strings.TrimSpace(credential.HandleID) != "" {
			hasHandle = true
			break
		}
	}
	if !hasHandle {
		return nil
	}
	if mode != llmproxy.ModeA2 {
		return fmt.Errorf("%w: agent %q uses a protected handle, which requires mode a2",
			ErrLLMProxyBindingConfig, agentID)
	}
	for _, credential := range credentials {
		if strings.TrimSpace(credential.HandleID) == "" {
			return fmt.Errorf("%w: agent %q mixes protected and ordinary credentials",
				ErrLLMProxyBindingConfig, agentID)
		}
	}
	return nil
}

func parseProxyCredential(agentID string, raw proxyCredentialBinding) (ProxyCredential, error) {
	credential := ProxyCredential{
		RouteID:     strings.TrimSpace(raw.RouteID),
		AuthKind:    llmproxy.AuthKind(strings.TrimSpace(raw.AuthKind)),
		SecretID:    strings.TrimSpace(raw.SecretID),
		HandleID:    strings.TrimSpace(raw.HandleID),
		WorkspaceID: strings.TrimSpace(raw.WorkspaceID),
	}
	if credential.AuthKind != "" && !credential.AuthKind.Valid() {
		return ProxyCredential{}, fmt.Errorf("%w: agent %q selects an unsupported auth kind",
			ErrLLMProxyBindingConfig, agentID)
	}
	sources := 0
	for _, value := range []string{credential.SecretID, credential.HandleID} {
		if value != "" {
			sources++
		}
	}
	if sources != 1 {
		return ProxyCredential{}, fmt.Errorf(
			"%w: agent %q must select exactly one of secret_id or handle_id",
			ErrLLMProxyBindingConfig, agentID)
	}
	if credential.HandleID != "" {
		if credential.WorkspaceID == "" {
			return ProxyCredential{}, fmt.Errorf(
				"%w: agent %q handle selection requires workspace_id",
				ErrLLMProxyBindingConfig, agentID)
		}
		if credential.AuthKind == "" {
			return ProxyCredential{}, fmt.Errorf(
				"%w: agent %q handle selection requires auth_kind",
				ErrLLMProxyBindingConfig, agentID)
		}
	}
	return credential, nil
}

// ValidateProxyBindingsConfig validates the complete profile config at save
// and launch/admission time.
func ValidateProxyBindingsConfig(config map[string]string) error {
	bindings, err := ProxyBindingsFromConfig(config)
	if err != nil {
		return err
	}
	if len(bindings) == 0 {
		return nil
	}
	mode, present, err := authmode.FromConfig(config)
	if err != nil {
		return err
	}
	if !present || mode != authmode.Managed {
		return fmt.Errorf(
			"%w: %s requires auth_mode=managed; set config.%s to the string \"{}\" through the executor profile API, then retry",
			ErrLLMProxyBindingConfig, LLMProxyBindingsConfigKey, LLMProxyBindingsConfigKey)
	}
	if err := validateProxyBindingLegacyConflicts(config, bindings); err != nil {
		return err
	}
	return nil
}

func validateProxyBindingLegacyConflicts(config map[string]string, bindings map[string]ProxyBinding) error {
	agents := proxyBindingAgents(bindings)
	if len(agents) == 0 {
		return nil
	}
	if raw := strings.TrimSpace(config["remote_credentials"]); raw != "" {
		var methodIDs []string
		if err := json.Unmarshal([]byte(raw), &methodIDs); err != nil {
			return fmt.Errorf("%w: remote_credentials is not a valid JSON array", ErrLLMProxyBindingConfig)
		}
		for _, methodID := range methodIDs {
			if agentID, ok := proxyBindingLegacyAgentID(methodID); ok {
				if _, exists := agents[agentID]; exists {
					return proxyBindingLegacyConflict("remote_credentials", agentID)
				}
			}
		}
	}
	if raw := strings.TrimSpace(config["remote_auth_secrets"]); raw != "" {
		var secrets map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &secrets); err != nil {
			return fmt.Errorf("%w: remote_auth_secrets is not a valid JSON object", ErrLLMProxyBindingConfig)
		}
		for methodID := range secrets {
			if agentID, ok := proxyBindingLegacyAgentID(methodID); ok {
				if _, exists := agents[agentID]; exists {
					return proxyBindingLegacyConflict("remote_auth_secrets", agentID)
				}
			}
		}
	}
	return nil
}

func proxyBindingLegacyAgentID(methodID string) (string, bool) {
	methodID = strings.TrimSpace(methodID)
	rest, ok := strings.CutPrefix(methodID, "agent:")
	if !ok {
		return "", false
	}
	agentID, _, ok := strings.Cut(rest, ":")
	agentID = strings.TrimSpace(agentID)
	if !ok || agentID == "" {
		return "", false
	}
	return agentID, true
}

func proxyBindingLegacyConflict(key, agentID string) error {
	return fmt.Errorf(
		"%w: %s conflicts with the saved %s selection for agent %q; set config.%s to \"{}\" and retry",
		ErrLLMProxyBindingConfig, key, LLMProxyBindingsConfigKey, agentID, LLMProxyBindingsConfigKey)
}

func proxyBindingAgents(bindings map[string]ProxyBinding) map[string]struct{} {
	agents := make(map[string]struct{}, len(bindings))
	for agentID := range bindings {
		agents[agentID] = struct{}{}
	}
	return agents
}

// ProxyBindingFor returns the selection for one concrete agent and whether it
// exists. Agent IDs are matched exactly after trimming.
func ProxyBindingFor(bindings map[string]ProxyBinding, agentID string) (ProxyBinding, bool) {
	if len(bindings) == 0 {
		return ProxyBinding{}, false
	}
	binding, ok := bindings[strings.TrimSpace(agentID)]
	return binding, ok
}

// SortedProxyBindingAgents returns the configured agent IDs for diagnostics.
func SortedProxyBindingAgents(bindings map[string]ProxyBinding) []string {
	agents := make([]string, 0, len(bindings))
	for agentID := range bindings {
		agents = append(agents, agentID)
	}
	sort.Strings(agents)
	return agents
}
