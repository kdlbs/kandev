package hostutility

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"sort"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/hostcli"
	agentctlutil "github.com/kandev/kandev/internal/agentctl/server/utility"
)

type HostSetupState string

const (
	HostSetupReady          HostSetupState = "ready"
	HostSetupSignInRequired HostSetupState = "sign_in_required"
	HostSetupUnverified     HostSetupState = "unverified"
)

const HostSetupScopeKandevServer = "kandev_server"

const (
	hostSetupAgentClaudeACP      = "claude-acp"
	hostSetupAgentCodexACP       = "codex-acp"
	hostSetupAgentCodexAppServer = "codex-app-server"
	hostSetupCodexBinary         = "codex"
)

type HostSetupReadiness struct {
	State           HostSetupState `json:"state"`
	ReasonCode      string         `json:"reason_code"`
	Scope           string         `json:"scope"`
	RuntimeRevision string         `json:"runtime_revision"`
	CheckedAt       time.Time      `json:"checked_at"`
	DurationMs      int            `json:"duration_ms"`
}

func SupportsHostSetup(agentType string) bool {
	return isHostSetupAgent(agentType)
}

const (
	hostSetupReasonVerified            = "verified"
	hostSetupReasonNotSignedIn         = "not_signed_in"
	hostSetupReasonUnsupportedContext  = "unsupported_context"
	hostSetupReasonMalformedResponse   = "malformed_response"
	hostSetupReasonCommandUnavailable  = "command_unavailable"
	hostSetupReasonCheckFailed         = "check_failed"
	hostSetupReasonTimeout             = "timeout"
	hostSetupReasonRuntimeNotReady     = "runtime_not_ready"
	hostSetupReasonEvidenceUnavailable = "evidence_unavailable"
)

// SetHostCLIRunner replaces the process boundary used for host setup checks.
// Passing nil restores the production runner.
func (m *Manager) SetHostCLIRunner(runner hostcli.Runner) {
	if runner == nil {
		runner = hostcli.ExecRunner{}
	}
	m.mu.Lock()
	m.hostCLIRunner = runner
	m.mu.Unlock()
}

func (m *Manager) hostSetupReadiness(
	ctx context.Context,
	ia agents.InferenceAgent,
	caps AgentCapabilities,
	evidence *agentctlutil.ProbeSetupAuth,
	started time.Time,
) *HostSetupReadiness {
	return m.hostSetupForCommand(ctx, ia, caps, evidence, started, agents.Command{})
}

func (m *Manager) hostSetupForCommand(
	ctx context.Context,
	ia agents.InferenceAgent,
	caps AgentCapabilities,
	evidence *agentctlutil.ProbeSetupAuth,
	started time.Time,
	selected agents.Command,
) *HostSetupReadiness {
	if !isHostSetupAgent(caps.AgentType) {
		return nil
	}
	setup := &HostSetupReadiness{
		State:      HostSetupUnverified,
		ReasonCode: hostSetupReasonEvidenceUnavailable,
		Scope:      HostSetupScopeKandevServer,
		DurationMs: int(time.Since(started).Milliseconds()),
	}
	defer func() {
		setup.CheckedAt = time.Now().UTC()
		setup.DurationMs = int(time.Since(started).Milliseconds())
	}()
	loginPath, loginErr := hostLoginExecutable(caps.AgentType)
	setup.RuntimeRevision = m.hostSetupRuntimeRevision(ctx, caps.AgentType, ia, loginPath, selected)
	if caps.AgentType == hostSetupAgentCodexAppServer {
		m.applyCodexAppServerSetupEvidence(ctx, ia, caps, evidence, setup, loginErr)
		return setup
	}
	if !hostSetupCredentialContextSupported(caps.AgentType, ia) {
		setup.ReasonCode = hostSetupReasonUnsupportedContext
		return setup
	}
	if loginErr != nil {
		setup.ReasonCode = hostSetupReasonCommandUnavailable
		return setup
	}
	if caps.Status == StatusAuthRequired {
		setup.State = HostSetupSignInRequired
		setup.ReasonCode = hostSetupReasonNotSignedIn
		return setup
	}
	if caps.Status != StatusOK {
		setup.ReasonCode = hostSetupReasonRuntimeNotReady
		return setup
	}
	cliEvidence := m.checkHostCLIAuth(ctx, caps.AgentType, loginPath)
	applyHostCLISetupEvidence(setup, cliEvidence)
	return setup
}

func (m *Manager) applyCodexAppServerSetupEvidence(
	_ context.Context,
	ia agents.InferenceAgent,
	caps AgentCapabilities,
	evidence *agentctlutil.ProbeSetupAuth,
	setup *HostSetupReadiness,
	loginErr error,
) {
	if caps.Status == StatusAuthRequired {
		applyHostSetupSignInPrerequisites(caps.AgentType, ia, setup, loginErr)
		return
	}
	if caps.Status != StatusOK {
		setup.ReasonCode = hostSetupReasonRuntimeNotReady
		return
	}
	if !hostSetupCredentialContextSupported(caps.AgentType, ia) {
		setup.ReasonCode = hostSetupReasonUnsupportedContext
		return
	}
	if evidence == nil {
		setup.ReasonCode = hostSetupReasonEvidenceUnavailable
		return
	}
	if evidence.State == agentctlutil.ProbeSetupAuthSignedIn {
		setup.State = HostSetupReady
		setup.ReasonCode = hostSetupReasonVerified
		return
	}
	if evidence.State == agentctlutil.ProbeSetupAuthSignedOut {
		applyHostSetupSignInPrerequisites(caps.AgentType, ia, setup, loginErr)
		return
	}
	setup.ReasonCode = evidence.ReasonCode
	if setup.ReasonCode == "" {
		setup.ReasonCode = hostSetupReasonEvidenceUnavailable
	}
}

func applyHostSetupSignInPrerequisites(
	agentType string,
	ia agents.InferenceAgent,
	setup *HostSetupReadiness,
	loginErr error,
) {
	if loginErr != nil {
		setup.ReasonCode = hostSetupReasonCommandUnavailable
		return
	}
	if !hostSetupCredentialContextSupported(agentType, ia) {
		setup.ReasonCode = hostSetupReasonUnsupportedContext
		return
	}
	setup.State = HostSetupSignInRequired
	setup.ReasonCode = hostSetupReasonNotSignedIn
}

func (m *Manager) checkHostCLIAuth(ctx context.Context, agentType, path string) *hostcli.AuthEvidence {
	runner := m.hostCLIProcessRunner()
	var result hostcli.AuthEvidence
	switch agentType {
	case hostSetupAgentClaudeACP:
		result = hostcli.CheckClaudeAuth(ctx, runner, path)
	case hostSetupAgentCodexACP:
		result = hostcli.CheckCodexAuth(ctx, runner, path)
	default:
		result = hostcli.AuthEvidence{State: hostcli.AuthStateUnknown, ReasonCode: hostSetupReasonUnsupportedContext}
	}
	return &result
}

func (m *Manager) hostCLIProcessRunner() hostcli.Runner {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.hostCLIRunner == nil {
		return hostcli.ExecRunner{}
	}
	return m.hostCLIRunner
}

func hostLoginExecutable(agentType string) (string, error) {
	if agentType == hostSetupAgentCodexAppServer {
		if path, err := exec.LookPath(hostSetupCodexBinary); err == nil {
			return path, nil
		}
		return exec.LookPath("npx")
	}
	name := ""
	switch agentType {
	case hostSetupAgentClaudeACP:
		name = "claude"
	case hostSetupAgentCodexACP:
		name = hostSetupCodexBinary
	default:
		return "", exec.ErrNotFound
	}
	return exec.LookPath(name)
}

func isHostSetupAgent(agentType string) bool {
	switch agentType {
	case hostSetupAgentClaudeACP, hostSetupAgentCodexACP, hostSetupAgentCodexAppServer:
		return true
	default:
		return false
	}
}

func hostSetupCredentialContextSupported(agentType string, ia agents.InferenceAgent) bool {
	if ia == nil || (agentType == hostSetupAgentCodexACP && os.Getenv("CODEX_PATH") != "") {
		return false
	}
	config := ia.InferenceConfig()
	if config == nil || !config.Supported || config.OperatorDefined {
		return false
	}
	if _, ok := ia.(agents.Agent); !ok {
		return false
	}
	return hostSetupRuntimeEnvironmentMatches(agentType, ia) && hostSetupProviderEnvironmentMatches(agentType, ia)
}

func hostSetupRuntimeEnvironmentMatches(agentType string, ia agents.InferenceAgent) bool {
	runtimeEnv := agents.RuntimeEnvFor(ia)
	stripEnv := agents.StripEnvFor(ia)
	keys := hostSetupCredentialEnvKeys(agentType)
	for _, key := range keys {
		hostValue, hostSet := os.LookupEnv(key)
		runtimeValue, override := runtimeEnv[key]
		if override && runtimeValue != hostValue {
			return false
		}
		if slices.Contains(stripEnv, key) && hostSet && hostValue != "" {
			return false
		}
	}
	return true
}

func hostSetupProviderEnvironmentMatches(agentType string, ia agents.InferenceAgent) bool {
	runtimeEnv := agents.RuntimeEnvFor(ia)
	for _, key := range hostSetupCustomProviderEnvKeys(agentType) {
		if os.Getenv(key) != "" || runtimeEnv[key] != "" {
			return false
		}
	}
	return true
}

func hostSetupCredentialEnvKeys(agentType string) []string {
	common := []string{"HOME", "USERPROFILE"}
	switch agentType {
	case hostSetupAgentClaudeACP:
		return append(common,
			"CLAUDE_CONFIG_DIR", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN",
			"ANTHROPIC_BASE_URL", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
			"AWS_PROFILE", "AWS_REGION", "GOOGLE_APPLICATION_CREDENTIALS", "CLOUD_ML_REGION",
		)
	default:
		return append(common, "CODEX_HOME", "OPENAI_API_KEY", "OPENAI_BASE_URL", "CODEX_PATH")
	}
}

func hostSetupCustomProviderEnvKeys(agentType string) []string {
	if agentType == hostSetupAgentClaudeACP {
		return []string{
			"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL",
			"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
		}
	}
	return []string{"OPENAI_BASE_URL", "CODEX_PATH"}
}

func applyHostCLISetupEvidence(setup *HostSetupReadiness, evidence *hostcli.AuthEvidence) {
	if evidence == nil {
		setup.ReasonCode = hostSetupReasonEvidenceUnavailable
		return
	}
	switch evidence.State {
	case hostcli.AuthStateSignedIn:
		setup.State = HostSetupReady
	case hostcli.AuthStateSignedOut:
		setup.State = HostSetupSignInRequired
	default:
		setup.State = HostSetupUnverified
	}
	setup.ReasonCode = evidence.ReasonCode
	if setup.ReasonCode == "" {
		setup.ReasonCode = hostSetupReasonEvidenceUnavailable
	}
}

// A signed-out probe may omit every observed version. Only the selected
// command and credential context identify a runtime across login.
func (m *Manager) hostSetupRuntimeRevision(ctx context.Context, agentType string, ia agents.InferenceAgent, loginPath string, selected agents.Command) string {
	if ia == nil {
		return ""
	}
	command, _, err := m.resolveInferenceCommand(ctx, agentType, ia, selected)
	if err != nil {
		return ""
	}
	environment := make(map[string]string)
	runtimeEnv := agents.RuntimeEnvFor(ia)
	for _, key := range hostSetupCredentialEnvKeys(agentType) {
		hostValue, _ := os.LookupEnv(key)
		runtimeValue, override := runtimeEnv[key]
		if override {
			environment[key] = "host=" + hostValue + "\x00runtime=" + runtimeValue
		} else {
			environment[key] = hostValue
		}
	}
	keys := make([]string, 0, len(environment))
	for key := range environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	orderedEnv := make([][2]string, 0, len(keys))
	for _, key := range keys {
		orderedEnv = append(orderedEnv, [2]string{key, environment[key]})
	}
	input, _ := json.Marshal(struct {
		AgentType   string
		Command     []string
		LoginPath   string
		Environment [][2]string
	}{agentType, command.Args(), loginPath, orderedEnv})
	mac := hmac.New(sha256.New, m.profileKey)
	_, _ = mac.Write(input)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:18])
}
