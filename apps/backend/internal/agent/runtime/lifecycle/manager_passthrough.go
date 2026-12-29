package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agent/mcpconfig"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	agentctlconfig "github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/passthroughconfig"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/githubauth"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

var (
	errPassthroughProcessReplaced = errors.New("passthrough process was replaced")
	errPassthroughPromptDelivery  = errors.New("passthrough prompt delivery failed")
)

// PreparePassthroughRunning marks a passthrough execution as running and
// returns a one-shot callback that publishes the corresponding AgentRunning
// event. Callers that hold a session serialization guard must invoke the
// callback after releasing that guard because event subscribers may re-enter
// it synchronously.
func (m *Manager) PreparePassthroughRunning(sessionID string) (func(), error) {
	return m.preparePassthroughRunningWithContext(context.Background(), sessionID)
}

func (m *Manager) preparePassthroughRunningWithContext(ctx context.Context, sessionID string) (func(), error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return nil, fmt.Errorf("no agent execution found for session: %s", sessionID)
	}

	var payload AgentEventPayload
	var updated *AgentExecution
	var alreadyRunning bool
	var validationErr error
	if err := m.executionStore.WithPromptLifecycleLock(execution.ID, func(current *AgentExecution) {
		// Revalidate the session mapping and passthrough mode while claiming the
		// transition. The initial lookup only supplies the execution ID to lock.
		if current.SessionID != sessionID {
			validationErr = fmt.Errorf("no agent execution found for session: %s", sessionID)
			return
		}
		if current.PassthroughProcessID == "" {
			validationErr = fmt.Errorf("session %s is not in passthrough mode", sessionID)
			return
		}

		// Only publish if not already running (prevents duplicate events).
		if current.Status == v1.AgentStatusRunning {
			alreadyRunning = true
			return
		}
		current.Status = v1.AgentStatusRunning
		updated = current
		// Passthrough turns are not bound to the ACP prompt turn captured by a
		// previous native dispatch. Clear that identity before publishing the
		// running snapshot so a delayed ready event cannot settle an unrelated
		// Kandev turn after a PTY prompt starts.
		current.promptTurnID = ""
		// Capture the payload under the same lock as the status claim so a
		// competing stop/failure cannot relabel the deferred event.
		payload = newAgentEventPayloadPromptLocked(current)
	}); err != nil {
		if errors.Is(err, ErrExecutionNotFound) {
			return nil, fmt.Errorf("no agent execution found for session: %s", sessionID)
		}
		return nil, err
	}
	if validationErr != nil {
		return nil, validationErr
	}
	if alreadyRunning {
		return func() {}, nil
	}
	m.persistExecutorRunning(ctx, updated)

	var publishOnce sync.Once
	return func() {
		publishOnce.Do(func() {
			_ = m.eventPublisher.publishAgentEventPayload(ctx, events.AgentRunning, payload)
		})
	}, nil
}

// MarkPassthroughRunning marks a passthrough execution as running when the user submits input
// via the terminal handler. It is a convenience wrapper around PreparePassthroughRunning that
// publishes the AgentRunning event immediately.
//
// Callers that hold the per-session cancellation guard (e.g. handleAgentReady) must use
// PreparePassthroughRunning and publish after releasing it, or use the contextual
// method with explicit subscriber ownership for synchronous guarded publication.
func (m *Manager) MarkPassthroughRunning(sessionID string) error {
	return m.MarkPassthroughRunningWithContext(context.Background(), sessionID)
}

// MarkPassthroughRunningWithContext preserves the caller context through synchronous
// publication. A guarded caller must explicitly convey ownership to subscribers.
func (m *Manager) MarkPassthroughRunningWithContext(ctx context.Context, sessionID string) error {
	publish, err := m.preparePassthroughRunningWithContext(ctx, sessionID)
	if err != nil {
		return err
	}
	publish()
	return nil
}

// WritePassthroughStdin writes data to the agent process stdin in passthrough mode.
// Returns an error if the session is not in passthrough mode or if writing fails.
// Note: For terminal handler input, use MarkPassthroughRunning directly since
// the terminal handler writes to PTY directly for performance.
func (m *Manager) WritePassthroughStdin(ctx context.Context, sessionID string, data string) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("no agent execution found for session: %s", sessionID)
	}

	if err := execution.validateBuiltinIntent(ctx); err != nil {
		return err
	}
	if execution.PassthroughProcessID == "" {
		return fmt.Errorf("session %s is not in passthrough mode", sessionID)
	}

	// Get the interactive runner from runtime
	interactiveRunner := m.passthroughRunnerForExecution(execution)
	if interactiveRunner == nil {
		return fmt.Errorf("interactive runner not available")
	}

	// Write to stdin
	if err := interactiveRunner.WriteStdin(execution.PassthroughProcessID, data); err != nil {
		return err
	}

	return nil
}

// IsPassthroughSession checks if the given session is running in passthrough (PTY) mode.
func (m *Manager) IsPassthroughSession(ctx context.Context, sessionID string) bool {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return false
	}
	return execution.PassthroughProcessID != ""
}

// ResizePassthroughPTY resizes the PTY for a passthrough process.
// Returns an error if the session is not in passthrough mode or if resizing fails.
func (m *Manager) ResizePassthroughPTY(ctx context.Context, sessionID string, cols, rows uint16) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("no agent execution found for session: %s", sessionID)
	}

	if execution.PassthroughProcessID == "" {
		return fmt.Errorf("session %s is not in passthrough mode", sessionID)
	}

	// Get the interactive runner from runtime
	interactiveRunner := m.passthroughRunnerForExecution(execution)
	if interactiveRunner == nil {
		return fmt.Errorf("interactive runner not available")
	}

	return interactiveRunner.ResizeBySession(sessionID, cols, rows)
}

// GetPassthroughBuffer returns the buffered output from the passthrough process.
// This is used for new subscribers to catch up on output.
func (m *Manager) GetPassthroughBuffer(ctx context.Context, sessionID string) (string, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return "", fmt.Errorf("no agent execution found for session: %s", sessionID)
	}

	if execution.PassthroughProcessID == "" {
		return "", fmt.Errorf("session %s is not in passthrough mode", sessionID)
	}

	// Get the interactive runner from runtime
	interactiveRunner := m.passthroughRunnerForExecution(execution)
	if interactiveRunner == nil {
		return "", fmt.Errorf("interactive runner not available")
	}

	chunks, ok := interactiveRunner.GetBuffer(execution.PassthroughProcessID)
	if !ok {
		return "", fmt.Errorf("passthrough process not found")
	}

	// Concatenate all chunks into a single string
	var buffer strings.Builder
	for _, chunk := range chunks {
		buffer.WriteString(chunk.Data)
	}

	return buffer.String(), nil
}

// buildPassthroughEnv builds the environment map for a passthrough session,
// including Kandev metadata and required credentials from the agent runtime config.
func (m *Manager) buildPassthroughEnv(ctx context.Context, execution *AgentExecution, requiredEnv []string) (map[string]string, error) {
	return m.buildPassthroughEnvForProfile(ctx, execution, requiredEnv, nil)
}

func (m *Manager) buildPassthroughEnvForProfile(
	ctx context.Context,
	execution *AgentExecution,
	requiredEnv []string,
	profileInfo *AgentProfileInfo,
) (map[string]string, error) {
	if err := hydrateExecutionAgentAuthPolicy(execution); err != nil {
		return nil, err
	}
	env := execution.RuntimeEnvironment()
	hasRuntimeSnapshot := env != nil
	if env == nil {
		env = make(map[string]string)
	}
	env["KANDEV_TASK_ID"] = execution.TaskID
	env["KANDEV_SESSION_ID"] = execution.SessionID
	env["KANDEV_AGENT_PROFILE_ID"] = execution.officeProfileID()
	env["KANDEV_EXECUTION_PROFILE_ID"] = execution.AgentProfileID
	if !hasRuntimeSnapshot {
		setTaskArtifactsEnv(env, execution.ExecutorType, execution.WorkspacePath)
		var err error
		mergeProfileInfo := profileInfo
		if execution.AgentAuthMode == authmode.Executor {
			mergeProfileInfo = executorModeProfileInfoByKeys(
				profileInfo,
				providerKeySet(execution.AgentProviderEnvKeys),
				execution.AgentProviderEnvKeyPrefixes,
			)
		}
		if mergeProfileInfo != nil {
			err = m.mergeAgentProfileEnvFromInfoWithPartial(ctx, mergeProfileInfo, env, false)
		} else {
			err = m.mergeAgentProfileEnvForExecution(ctx, execution, env)
		}
		if err != nil {
			return nil, fmt.Errorf("resolve passthrough profile environment: %w", err)
		}
	}
	if m.credsMgr != nil && !isSSHPassthrough(execution) && execution.AgentAuthMode != authmode.Executor {
		for _, credKey := range requiredEnv {
			if value, err := m.credsMgr.GetCredentialValue(ctx, credKey); err == nil && value != "" {
				env[credKey] = value
			}
		}
	}
	if isSSHPassthrough(execution) {
		passthroughRequest := &ExecutorCreateRequest{
			Env:                   env,
			ApprovedSecretEnvKeys: execution.sshApprovedEnvKeys,
			AgentAuthMode:         execution.AgentAuthMode,
			AgentProviderEnvKeys:  execution.AgentProviderEnvKeys,
		}
		env = sshRemoteAgentEnv(passthroughRequest)
		if env == nil {
			env = make(map[string]string)
		}
		env["KANDEV_TASK_ID"] = execution.TaskID
		env["KANDEV_SESSION_ID"] = execution.SessionID
		env["KANDEV_AGENT_PROFILE_ID"] = execution.officeProfileID()
		env["KANDEV_EXECUTION_PROFILE_ID"] = execution.AgentProfileID
	}
	if execution.AgentAuthMode == authmode.Executor {
		keys := append([]string(nil), execution.AgentProviderEnvKeys...)
		if execution.AgentID == copilotAgentID {
			keys = append(keys, ghTokenKey, gitHubTokenKey)
		}
		filterProviderEnvByKeys(env, keys, execution.AgentProviderEnvKeyPrefixes)
		if execution.AgentID == copilotAgentID {
			agentctlconfig.DeactivateManagedGitTools(
				env,
				env[githubauth.CredentialCLIShimDirEnv],
				env[githubauth.CredentialCLIBashEnvEnv],
			)
		}
	}
	// Merge env vars contributed by the passthrough MCP strategy (e.g. opencode's
	// OPENCODE_CONFIG) after filtering so the trusted overlay survives executor mode.
	for key, value := range getPassthroughMCPEnv(execution) {
		env[key] = value
	}
	return env, nil
}

// startPassthroughShell starts the shell session for a passthrough execution.
// Non-fatal errors are logged with the provided warning message.
func (m *Manager) startPassthroughShell(ctx context.Context, execution *AgentExecution, shellWarnMsg string) {
	client, release := execution.AcquireAgentCtlClient()
	defer release()
	if client == nil {
		return
	}
	if err := client.StartShell(ctx); err != nil {
		m.logger.Warn(shellWarnMsg,
			zap.String("execution_id", execution.ID),
			zap.Error(err))
	} else {
		m.logger.Info("shell session started for passthrough mode",
			zap.String("execution_id", execution.ID))
	}
}

// resolvedPassthrough holds the agent config, passthrough config, runtime config, and profile
// info resolved from an execution. Used as the basis for building passthrough commands.
type resolvedPassthrough struct {
	agentID      string
	agentConfig  agents.Agent
	agent        agents.PassthroughAgent
	pt           agents.PassthroughConfig
	rt           *agents.RuntimeConfig
	profile      *AgentProfileInfo
	mcpOperation *preparedMCPOperation
}

// resolvePassthroughAgent loads the agent config and profile for a passthrough execution.
// Shared by passthroughAgentCommand, freshPassthroughCommand, and ResumePassthroughSession.
func (m *Manager) resolvePassthroughAgent(ctx context.Context, execution *AgentExecution) (*resolvedPassthrough, error) {
	agentConfig, profileInfo, err := m.getAgentConfigAndProfileForExecution(ctx, execution)
	if err != nil {
		return nil, fmt.Errorf("failed to get agent config: %w", err)
	}

	ptAgent, ok := agentConfig.(agents.PassthroughAgent)
	if !ok {
		return nil, fmt.Errorf("agent %s does not support passthrough mode", agentConfig.ID())
	}

	if err := validatePassthroughProvider(profileInfo); err != nil {
		return nil, err
	}

	return &resolvedPassthrough{
		agentID:     agentConfig.ID(),
		agentConfig: agentConfig,
		agent:       ptAgent,
		pt:          ptAgent.PassthroughConfig(),
		rt:          agentConfig.Runtime(),
		profile:     profileInfo,
	}, nil
}

func validatePassthroughProvider(profile *AgentProfileInfo) error {
	if profile == nil || profile.ProviderKind != settingsmodels.ProviderKindOpenAICompatible {
		return nil
	}
	return errors.New("CLI passthrough cannot use an OpenAI-compatible provider")
}

// promptForPassthroughCommand returns the prompt that should be passed to
// BuildPassthroughCommand.
//
// When the agent has a PromptFlag, the prompt rides that flag and is returned
// here. When it does not, the prompt is suppressed: BuildPassthroughCommand
// would otherwise append it as a positional argument, which interactive TUIs
// (claude, codex, fuelclaude, …) ignore or misinterpret — e.g. `zsh -ic
// "fuelclaude --model opus" "<prompt>"` drops the prompt as an unreferenced
// positional and the agent starts at an empty prompt. In the no-flag case the
// prompt is delivered instead via PTY stdin in autoInjectInitialPrompt.
//
// AutoInjectPrompt alone no longer gates suppression: a custom TUI agent with
// neither a PromptFlag nor AutoInjectPrompt (the default for agents built from
// a tui_config) would otherwise have no delivery path at all, so suppression is
// keyed on the absence of a PromptFlag, which is the actual "can't carry the
// prompt on the CLI" condition.
func promptForPassthroughCommand(pt agents.PassthroughConfig, taskDescription string) string {
	if pt.PromptFlag.IsEmpty() {
		return ""
	}
	return taskDescription
}

const (
	// metadataKeyPassthroughMCPFiles tracks config files kandev wrote for the
	// passthrough MCP injection so they can be removed when the execution ends.
	metadataKeyPassthroughMCPFiles = "passthrough_mcp_files"
	// metadataKeyPassthroughMCPEnv carries env vars the MCP strategy needs on the
	// agent process (e.g. opencode's OPENCODE_CONFIG), merged in buildPassthroughEnv.
	metadataKeyPassthroughMCPEnv = "passthrough_mcp_env"
	// kandevMCPServerName is the reserved name of kandev's own HTTP MCP server,
	// which exposes the task tools to the agent.
	kandevMCPServerName = "kandev"
)

// redactPassthroughArgs masks secret-bearing MCP override values before the
// command is logged. Codex injects MCP servers via `-c mcp_servers.<name>.<key>=<json>`
// argv (no file-based option), so env vars and HTTP headers — which commonly
// carry tokens — would otherwise be written verbatim into backend logs. The
// real (unredacted) args are still what's executed; only the log copy is masked.
func redactPassthroughArgs(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = redactMCPArg(a)
	}
	return out
}

func passthroughCommandForLog(execution *AgentExecution, args []string) []string {
	if isSSHPassthrough(execution) {
		return []string{"remote CLI", "<arguments omitted>"}
	}
	return redactPassthroughArgs(args)
}

func redactMCPArg(arg string) string {
	if !strings.HasPrefix(arg, "mcp_servers.") {
		return arg
	}
	eq := strings.IndexByte(arg, '=')
	if eq < 0 {
		return arg
	}
	key := arg[:eq]
	if strings.HasSuffix(key, ".env") || strings.HasSuffix(key, ".http_headers") {
		return key + "=<redacted>"
	}
	return arg
}

func passthroughMCPConfigPort(execution *AgentExecution) int {
	if execution == nil {
		return 0
	}
	if execution.standalonePort > 0 {
		return execution.standalonePort
	}
	return execution.metadataInt("standalone_port")
}

func safePassthroughMCPConfigName(value string) string {
	if value == "" {
		return "session"
	}
	var out strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			out.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			out.WriteRune(r)
		case r >= '0' && r <= '9':
			out.WriteRune(r)
		case r == '-' || r == '_' || r == '.':
			out.WriteRune(r)
		default:
			out.WriteByte('_')
		}
	}
	return out.String()
}

// applyPassthroughMCP resolves the session's MCP servers (kandev's own server
// plus the profile's configured servers), runs the agent's passthrough MCP
// strategy, materializes any config files, records them for cleanup, stores the
// strategy's env vars on the execution (merged later in buildPassthroughEnv),
// and returns the extra CLI args to append to the passthrough command. It is a
// no-op for agents that declare no strategy.
func (m *Manager) applyPassthroughMCP(
	ctx context.Context,
	execution *AgentExecution,
	pt agents.PassthroughConfig,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
) ([]string, error) {
	prepared, err := m.applyPassthroughMCPWithPreparation(ctx, execution, pt, agentConfig, profileInfo, nil)
	return prepared.args, err
}

type preparedPassthroughMCP struct {
	args      []string
	operation *preparedMCPOperation
}

func (m *Manager) applyPassthroughMCPWithPreparation(
	ctx context.Context,
	execution *AgentExecution,
	pt agents.PassthroughConfig,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
	progress *prepareProgressRecorder,
) (preparedPassthroughMCP, error) {
	if pt.MCPStrategy == nil {
		return preparedPassthroughMCP{}, nil
	}
	// Refuse an unsafe workspace before any file or environment delivery.
	paths, err := m.passthroughMCPPathsFor(ctx, execution, pt.MCPStrategy)
	if err != nil {
		return preparedPassthroughMCP{}, err
	}
	operation, err := m.prepareExecutionMCP(ctx, execution, agentConfig)
	if err != nil {
		return preparedPassthroughMCP{}, err
	}
	filterPassthroughMCPServers(operation, pt.MCPStrategy)
	if isSSHPassthrough(execution) {
		return m.applySSHPassthroughMCP(ctx, execution, pt, agentConfig, profileInfo, operation)
	}
	if isCursorMCPAuthStrategy(pt.MCPStrategy) {
		if err := m.prepareCursorMCPAuthWithProgress(execution, profileInfo, execution.ExecutorType, pt.MCPStrategy, progress); err != nil {
			return preparedPassthroughMCP{}, err
		}
		if err := m.reconcileAndMaterializeCursorProjectMCPWithPreparation(ctx, execution, agentConfig, profileInfo, execution.ExecutorType, pt.MCPStrategy, progress, operation); err != nil {
			return preparedPassthroughMCP{}, err
		}
		return preparedPassthroughMCP{operation: operation}, nil
	}
	if err := m.prepareCursorMCPAuth(execution, profileInfo, execution.ExecutorType, pt.MCPStrategy); err != nil {
		return preparedPassthroughMCP{}, err
	}
	// passthroughMCPServers always returns at least the kandev server (or an
	// error when the port is unavailable), so the strategy receives a non-empty
	// list; each strategy guards its own empty-after-filtering case.
	servers, err := m.passthroughMCPServers(ctx, execution, agentConfig, profileInfo, execution.ExecutorType, pt.MCPStrategy, operation)
	if err != nil {
		return preparedPassthroughMCP{}, err
	}
	artifacts, err := pt.MCPStrategy.BuildPassthroughMCP(servers, paths)
	if err != nil {
		return preparedPassthroughMCP{}, fmt.Errorf("build passthrough MCP config: %w", err)
	}
	if _, err := m.writePassthroughMCPFiles(ctx, execution, artifacts.Files); err != nil {
		return preparedPassthroughMCP{}, err
	}
	setPassthroughMCPEnv(execution, artifacts.Env)
	operation.servers = servers
	return preparedPassthroughMCP{args: artifacts.Args, operation: operation}, nil
}

// passthroughMCPServers returns kandev's own HTTP MCP server followed by the
// profile's resolved MCP servers and any discovered Cursor plugin MCP servers.
func (m *Manager) passthroughMCPServers(
	ctx context.Context,
	execution *AgentExecution,
	agentConfig agents.Agent,
	profileInfo *AgentProfileInfo,
	executorType string,
	strategy mcpconfig.PassthroughMCPStrategy,
	operations ...*preparedMCPOperation,
) ([]agentctltypes.McpServer, error) {
	port := passthroughMCPConfigPort(execution)
	if port <= 0 {
		return nil, fmt.Errorf("standalone port unavailable for passthrough MCP config")
	}
	var operation *preparedMCPOperation
	if len(operations) > 0 {
		operation = operations[0]
	}
	if operation == nil {
		var err error
		operation, err = m.prepareExecutionMCP(ctx, execution, agentConfig)
		if err != nil {
			return nil, err
		}
	}
	client, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if client == nil {
		return nil, fmt.Errorf("agent helper is unavailable for passthrough MCP delivery")
	}
	coreURL, err := m.agentMCPURL(execution, client, port, builtinCoreMCPPath)
	if err != nil {
		return nil, fmt.Errorf("build passthrough MCP endpoint: %w", err)
	}
	return builtinPassthroughMCPServers(execution, client, coreURL, operation.servers)
}

// passthroughMCPPaths computes the filesystem locations a strategy may use: a
// kandev-owned temp config path (for file+flag / file+env strategies) and the
// workspace dir (for project-local file strategies like Cursor).
func (m *Manager) passthroughMCPPaths(execution *AgentExecution) mcpconfig.PassthroughPaths {
	root := m.dataDir
	if root == "" {
		root = filepath.Join(os.TempDir(), "kandev")
	}
	name := safePassthroughMCPConfigName(execution.SessionID)
	if execution.SessionID == "" {
		name = safePassthroughMCPConfigName(execution.ID)
	}
	return mcpconfig.PassthroughPaths{
		TempConfigPath: filepath.Join(root, "passthrough-mcp", name+".json"),
		WorkspaceDir:   execution.WorkspacePath,
	}
}

// writePassthroughMCPFiles materializes the strategy's config files and records
// a fingerprint claim for every file kandev owns. An existing MergeKey file is
// owned only when its bytes match a known Kandev generation; otherwise it is a
// user/unknown file and teardown leaves it alone.
//
// It reports whether every generated file was actually materialized by this
// call. A merge can leave a malformed or unreadable user file untouched, so a
// nil error alone is not proof that the host entries reached the file.
func (m *Manager) writePassthroughMCPFiles(ctx context.Context, execution *AgentExecution, files []mcpconfig.PassthroughConfigFile) (bool, error) {
	written := getPassthroughMCPFiles(execution)
	generated, materialized := 0, true
	for _, f := range files {
		if f.Path == "" {
			continue
		}
		generated++
		ok, wrote, err := m.materializePassthroughFile(ctx, execution, f)
		if err != nil {
			return false, err
		}
		materialized = materialized && wrote
		if ok {
			written = appendUnique(written, f.Path)
		} else {
			written = removePassthroughMCPFile(written, f.Path)
		}
	}
	setPassthroughMCPFiles(execution, written)
	if m.executionStore != nil {
		if _, tracked := m.executionStore.Get(execution.ID); tracked {
			// Workspace-only executions are already registered when promotion
			// materializes their project file. Persist the claim immediately so
			// backend recovery can distinguish it from a user file.
			m.persistExecutorRunning(context.WithoutCancel(context.Background()), execution)
		}
	}
	return generated > 0 && materialized, nil
}

// materializePassthroughFile writes one config file and reports whether kandev
// owns the result (true = track for cleanup) and whether this call actually
// wrote it. It refuses to write through an existing symlink (a malicious repo
// could point it outside the worktree), guards against a symlinked parent
// escaping the worktree, and creates new files with O_EXCL. For an existing
// MergeKey file, Kandev preserves the user's entries and records ownership only
// when the existing bytes match a known Kandev generation.
func (m *Manager) materializePassthroughFile(ctx context.Context, execution *AgentExecution, f mcpconfig.PassthroughConfigFile) (bool, bool, error) {
	lockFile, err := acquirePassthroughMCPFileLock(ctx, f.Path)
	if err != nil {
		return false, false, err
	}
	defer func() {
		if releaseErr := releasePassthroughMCPFileLock(lockFile); releaseErr != nil {
			m.logger.Warn("failed to release passthrough MCP file lock",
				zap.String("path", f.Path), zap.Error(releaseErr))
		}
	}()
	m.passthroughMCPMu.Lock()
	defer m.passthroughMCPMu.Unlock()
	return m.materializePassthroughFileLocked(execution, f)
}

func (m *Manager) materializePassthroughFileLocked(execution *AgentExecution, f mcpconfig.PassthroughConfigFile) (bool, bool, error) {
	if f.Exclusive {
		return m.createExclusivePassthroughFileLocked(execution, f)
	}
	if escapes, err := workspacePathEscapes(execution.WorkspacePath, f.Path); err != nil {
		return false, false, fmt.Errorf("validate passthrough MCP config path: %w", err)
	} else if escapes {
		m.logger.Warn("passthrough MCP config path escapes workspace via symlink; skipping",
			zap.String("path", f.Path))
		m.forgetPassthroughMCPClaimLocked(execution, f.Path)
		return false, false, nil
	}

	info, statErr := os.Lstat(f.Path)
	switch {
	case statErr == nil && info.Mode()&os.ModeSymlink != 0:
		// Never write through an existing symlink — it could redirect the write
		// outside the worktree. Applies to both merge and create.
		m.logger.Warn("passthrough MCP config is a symlink; leaving it untouched",
			zap.String("path", f.Path))
		m.forgetPassthroughMCPClaimLocked(execution, f.Path)
		return false, false, nil
	case statErr == nil && f.MergeKey != "":
		return m.materializeExistingMergeFileLocked(execution, f)
	case statErr == nil:
		return m.overwritePassthroughFileLocked(execution, f)
	case !os.IsNotExist(statErr):
		return false, false, fmt.Errorf("lstat passthrough MCP config: %w", statErr)
	default:
		return m.createPassthroughFileLocked(execution, f)
	}
}

func (m *Manager) materializeExistingMergeFileLocked(execution *AgentExecution, f mcpconfig.PassthroughConfigFile) (bool, bool, error) {
	content, readErr := os.ReadFile(f.Path)
	knownOwned := readErr == nil && m.knownPassthroughMCPGenerationLocked(f.Path, passthroughMCPFingerprint(content))
	wrote, err := m.mergePassthroughConfig(f)
	if err != nil {
		return false, false, err
	}
	if !knownOwned {
		// An existing MergeKey file with no matching Kandev generation is
		// user/unknown owned. It may contain a stale Kandev entry, but its
		// teardown ownership remains with the user.
		m.forgetPassthroughMCPClaimLocked(execution, f.Path)
		return false, wrote, nil
	}
	merged, err := os.ReadFile(f.Path)
	if err != nil {
		return false, false, fmt.Errorf("read merged passthrough MCP config: %w", err)
	}
	fingerprint := passthroughMCPFingerprint(merged)
	m.adoptPassthroughMCPGenerationLocked(f.Path, fingerprint)
	m.recordPassthroughMCPClaimLocked(execution, passthroughMCPFileClaim{
		Path: f.Path, Fingerprint: fingerprint, Owned: true,
	})
	return true, wrote, nil
}

func (m *Manager) overwritePassthroughFileLocked(execution *AgentExecution, f mcpconfig.PassthroughConfigFile) (bool, bool, error) {
	if err := os.WriteFile(f.Path, f.Content, 0o600); err != nil {
		return false, false, fmt.Errorf("write passthrough MCP config: %w", err)
	}
	m.recordPassthroughMCPClaimLocked(execution, passthroughMCPFileClaim{
		Path: f.Path, Fingerprint: passthroughMCPFingerprint(f.Content), Owned: true,
	})
	return true, true, nil
}

func (m *Manager) createPassthroughFileLocked(execution *AgentExecution, f mcpconfig.PassthroughConfigFile) (bool, bool, error) {
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return false, false, fmt.Errorf("create passthrough MCP config dir: %w", err)
	}
	owned, err := m.writeFileNoFollow(f.Path, f.Content)
	if err != nil {
		return false, false, err
	}
	if owned {
		m.recordPassthroughMCPClaimLocked(execution, passthroughMCPFileClaim{
			Path: f.Path, Fingerprint: passthroughMCPFingerprint(f.Content), Owned: true,
		})
	} else {
		m.forgetPassthroughMCPClaimLocked(execution, f.Path)
	}
	return owned, owned, nil
}

// mergePassthroughConfig merges kandev's servers (f.Content's f.MergeKey object)
// into the existing regular file at f.Path, preserving the user's other entries.
// A malformed or unreadable existing file is left untouched (logged), never
// clobbered. The file is confirmed to be a regular file (not a symlink) by the
// caller before this runs. It reports whether the merged bytes were written.
func (m *Manager) mergePassthroughConfig(f mcpconfig.PassthroughConfigFile) (bool, error) {
	existing, err := os.ReadFile(f.Path)
	if err != nil {
		m.logger.Warn("cannot read existing MCP config to merge; leaving it untouched",
			zap.String("path", f.Path), zap.Error(err))
		return false, nil
	}
	merged, err := mcpconfig.MergeJSONUnderKey(existing, f.Content, f.MergeKey)
	if err != nil {
		m.logger.Warn("cannot merge into existing MCP config; leaving it untouched",
			zap.String("path", f.Path), zap.Error(err))
		return false, nil
	}
	if err := os.WriteFile(f.Path, merged, 0o600); err != nil {
		return false, fmt.Errorf("write merged passthrough MCP config: %w", err)
	}
	return true, nil
}

// writeFileNoFollow creates path with O_EXCL so it never follows or overwrites
// an existing leaf (including a symlink). A concurrently-created file is treated
// as "leave it alone" rather than an error.
func (m *Manager) writeFileNoFollow(path string, content []byte) (bool, error) {
	return passthroughconfig.CreateNoFollow(path, content)
}

// workspacePathEscapes reports whether path — assumed to live under
// workspaceDir — would, after resolving symlinks on its deepest existing
// ancestor, land outside workspaceDir. Files not lexically under workspaceDir
// (kandev's own temp configs) are exempt and return false. An empty
// workspaceDir disables the check.
func workspacePathEscapes(workspaceDir, path string) (bool, error) {
	return passthroughconfig.PathEscapesWorkspace(workspaceDir, path)
}

func (m *Manager) cleanupPassthroughMCPConfig(execution *AgentExecution) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m.cleanupPassthroughMCPConfigWithContext(ctx, execution)
}

func (m *Manager) cleanupPassthroughMCPConfigWithContext(ctx context.Context, execution *AgentExecution) {
	if execution != nil {
		defer execution.clearProjectMCPDelivery()
	}
	if isSSHPassthrough(execution) {
		m.cleanupSSHPassthroughConfig(ctx, execution)
		return
	}
	for _, claim := range getPassthroughMCPClaims(execution) {
		lockFile, err := acquirePassthroughMCPFileLock(ctx, claim.Path)
		if err != nil {
			m.logger.Warn("failed to acquire passthrough MCP file lock for cleanup",
				zap.String("path", claim.Path), zap.Error(err))
			m.passthroughMCPMu.Lock()
			m.forgetPassthroughMCPClaimLocked(execution, claim.Path)
			m.passthroughMCPMu.Unlock()
			continue
		}
		m.passthroughMCPMu.Lock()
		m.cleanupPassthroughMCPClaimLocked(execution, claim)
		if err := releasePassthroughMCPFileLock(lockFile); err != nil {
			m.logger.Warn("failed to release passthrough MCP file lock after cleanup",
				zap.String("path", claim.Path), zap.Error(err))
		}
		m.forgetPassthroughMCPClaimLocked(execution, claim.Path)
		m.passthroughMCPMu.Unlock()
	}
	if execution != nil {
		execution.deleteMetadataValues(metadataKeyPassthroughMCPFiles, metadataKeyPassthroughMCPEnv)
	}
}

func removePassthroughMCPFile(files []string, path string) []string {
	filtered := files[:0]
	for _, file := range files {
		if filepath.Clean(file) != filepath.Clean(path) {
			filtered = append(filtered, file)
		}
	}
	return filtered
}

func appendUnique(list []string, value string) []string {
	for _, v := range list {
		if v == value {
			return list
		}
	}
	return append(list, value)
}

// getPassthroughMCPFiles reads the recorded config-file list, tolerating both
// []string (in-memory) and []interface{} (JSON-decoded after a restart).
func getPassthroughMCPFiles(execution *AgentExecution) []string {
	if execution == nil {
		return nil
	}
	value, _ := execution.metadataValue(metadataKeyPassthroughMCPFiles)
	switch v := value.(type) {
	case []string:
		return append([]string(nil), v...)
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func setPassthroughMCPFiles(execution *AgentExecution, files []string) {
	execution.setMetadataValue(metadataKeyPassthroughMCPFiles, files)
}

// getPassthroughMCPEnv reads the recorded MCP env map, tolerating both
// map[string]string and map[string]interface{} (JSON-decoded after a restart).
// Like getPassthroughMCPFiles it returns a copy, so a caller that mutates the
// result cannot reach the stored map behind metadataMu's back.
func getPassthroughMCPEnv(execution *AgentExecution) map[string]string {
	if execution == nil {
		return nil
	}
	value, _ := execution.metadataValue(metadataKeyPassthroughMCPEnv)
	switch v := value.(type) {
	case map[string]string:
		out := make(map[string]string, len(v))
		maps.Copy(out, v)
		return out
	case map[string]interface{}:
		out := make(map[string]string, len(v))
		for key, item := range v {
			if s, ok := item.(string); ok {
				out[key] = s
			}
		}
		return out
	default:
		return nil
	}
}

func setPassthroughMCPEnv(execution *AgentExecution, env map[string]string) {
	if len(env) == 0 {
		return
	}
	execution.setMetadataValue(metadataKeyPassthroughMCPEnv, env)
}

// passthroughCommand keeps the wrapper snapshot with the command it belongs to.
type passthroughCommand struct {
	agents.Command
	wrapper       launchwrapper.Spec
	initialPrompt string
	startupInput  *initialPromptInput
}

// passthroughAgentCommand validates passthrough support and builds the command for a passthrough session.
// Returns the PassthroughAgent, PassthroughConfig, RuntimeConfig pointer, command, and any error.
func (m *Manager) passthroughAgentCommand(ctx context.Context, execution *AgentExecution, profileInfo *AgentProfileInfo) (agents.PassthroughAgent, agents.PassthroughConfig, *agents.RuntimeConfig, passthroughCommand, error) {
	agent, pt, rt, cmd, _, err := m.passthroughAgentCommandWithPreparation(ctx, execution, profileInfo, nil)
	return agent, pt, rt, cmd, err
}

func (m *Manager) passthroughAgentCommandWithPreparation(ctx context.Context, execution *AgentExecution, profileInfo *AgentProfileInfo, progress *prepareProgressRecorder) (agents.PassthroughAgent, agents.PassthroughConfig, *agents.RuntimeConfig, passthroughCommand, *preparedMCPOperation, error) {
	agentConfig, err := m.getAgentConfigForExecution(execution)
	if err != nil {
		return nil, agents.PassthroughConfig{}, nil, passthroughCommand{}, nil, fmt.Errorf("failed to get agent config: %w", err)
	}

	ptAgent, ok := agentConfig.(agents.PassthroughAgent)
	if !ok {
		return nil, agents.PassthroughConfig{}, nil, passthroughCommand{}, nil, fmt.Errorf("agent %s does not support passthrough mode", agentConfig.ID())
	}

	pt := ptAgent.PassthroughConfig()
	rt := agentConfig.Runtime()
	taskDescription := getTaskDescriptionFromMetadata(execution)
	var startupInput *initialPromptInput
	if input := execution.initialPromptInput.Load(); input != nil {
		startupInput = input
		taskDescription, err = m.preparePassthroughStartupPrompt(ctx, execution, input.taskDescription, input.attachments)
	} else {
		taskDescription, err = m.preparePassthroughCommentPrompt(ctx, execution, taskDescription)
	}
	if err != nil {
		return nil, agents.PassthroughConfig{}, nil, passthroughCommand{}, nil, err
	}
	promptForCmd := promptForPassthroughCommand(pt, taskDescription)
	flags, prefix, err := m.resolveProfileLaunchTokens(profileInfo)
	if err != nil {
		return nil, agents.PassthroughConfig{}, nil, passthroughCommand{}, nil, err
	}
	baseCommand, err := m.passthroughBaseCommand(ctx, agentConfig, execution, profileInfo)
	if err != nil {
		return nil, agents.PassthroughConfig{}, nil, passthroughCommand{}, nil, err
	}
	mcpArgs, err := m.applyPassthroughMCPWithPreparation(ctx, execution, pt, agentConfig, profileInfo, progress)
	if err != nil {
		return nil, agents.PassthroughConfig{}, nil, passthroughCommand{}, nil, err
	}

	cmd := ptAgent.BuildPassthroughCommand(agents.PassthroughOptions{
		Runtime:          execution.RuntimeName,
		Model:            effectivePassthroughModel(execution, profileInfo),
		SessionID:        execution.ACPSessionID(),
		Prompt:           promptForCmd,
		PermissionValues: profilePermissionValues(profileInfo),
		MCPArgs:          mcpArgs.args,
		CLIFlagTokens:    flags,
		BaseCommand:      baseCommand,
	})
	if cmd.IsEmpty() {
		return nil, agents.PassthroughConfig{}, nil, passthroughCommand{}, nil, fmt.Errorf("passthrough command is empty for agent %s", agentConfig.ID())
	}
	return ptAgent, pt, rt, passthroughCommand{
		Command: cmd, wrapper: launchwrapper.Profile(prefix), initialPrompt: taskDescription, startupInput: startupInput,
	}, mcpArgs.operation, nil
}

// buildInteractiveStartRequest builds the InteractiveStartRequest for a passthrough session.
// immediateStart overrides pt.WaitForTerminal when true (used for restart/resume where the
// terminal WebSocket is already connected).
func buildInteractiveStartRequest(sessionID string, execution *AgentExecution, pt agents.PassthroughConfig, env map[string]string, cmd passthroughCommand, stripEnv []string, immediateStart bool) process.InteractiveStartRequest {
	return process.InteractiveStartRequest{
		SessionID:     sessionID,
		LaunchWrapper: launchwrapper.Profile(cmd.wrapper.Argv),
		Command:       cmd.Args(),
		// Redacted copy logged in place of Command by the interactive runner so
		// Codex MCP `-c` overrides (env/headers tokens) never reach process logs.
		LogCommand:      redactPassthroughArgs(cmd.Args()),
		WorkingDir:      execution.WorkspacePath,
		Env:             env,
		StripEnv:        stripEnv,
		PromptPattern:   pt.PromptPattern,
		IdleTimeout:     pt.IdleTimeout,
		BufferMaxBytes:  pt.BufferMaxBytes,
		StatusDetector:  pt.StatusDetector,
		CheckInterval:   pt.CheckInterval,
		StabilityWindow: pt.StabilityWindow,
		ImmediateStart:  immediateStart,
		DefaultCols:     120,
		DefaultRows:     40,
	}
}

// startInteractiveProcess launches the interactive PTY process for a passthrough session.
// Returns the process info on success.
func (m *Manager) startInteractiveProcess(ctx context.Context, execution *AgentExecution, pt agents.PassthroughConfig, env map[string]string, cmd passthroughCommand, stripEnv []string, operation *preparedMCPOperation) (*process.InteractiveProcessInfo, error) {
	interactiveRunner := m.passthroughRunnerForExecution(execution)
	if interactiveRunner == nil {
		return nil, fmt.Errorf("interactive runner not available for passthrough mode")
	}

	// Always start immediately with default dimensions (120×40). The first resize
	// from the terminal WebSocket will correct the size. Without immediate start,
	// WaitForTerminal agents deadlock: the frontend won't connect the terminal
	// until the session leaves STARTING, but the process never starts without a resize.
	// This matches ResumePassthroughSession and restartPassthroughProcess.
	startReq := buildInteractiveStartRequest(execution.SessionID, execution, pt, env, cmd, stripEnv, true)
	startReq.InitialPromptChunks = passthroughInitialPromptChunks(passthroughPromptText(execution, cmd.initialPrompt), pt)

	processInfo, err := m.startPassthroughWithMCP(ctx, execution, interactiveRunner, startReq, operation)
	if err != nil {
		m.updateExecutionError(execution.ID, "failed to start passthrough session: "+err.Error())
		return nil, fmt.Errorf("failed to start passthrough session: %w", err)
	}
	return processInfo, nil
}

func passthroughPromptText(execution *AgentExecution, prepared ...string) string {
	if len(prepared) > 0 && prepared[0] != "" {
		return prepared[0]
	}
	return getTaskDescriptionFromMetadata(execution)
}

func passthroughInitialPromptChunks(prompt string, pt agents.PassthroughConfig) int {
	if !pt.PromptFlag.IsEmpty() || prompt == "" {
		return 0
	}
	return len(agents.PlanPassthroughStdinChunks(prompt, pt))
}

// startPassthroughSession starts an agent in passthrough mode (direct terminal interaction).
// Instead of using ACP protocol, the agent's stdin/stdout is passed through directly.
func (m *Manager) startPassthroughSession(ctx context.Context, execution *AgentExecution, profileInfo *AgentProfileInfo) error {
	if m.passthroughRunnerForExecution(execution) == nil {
		return fmt.Errorf("interactive runner not available for passthrough mode")
	}
	if err := m.requireExecutionSelectionCompatibility(ctx, execution); err != nil {
		return err
	}
	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	current, exists := m.executionStore.Get(execution.ID)
	if !exists || current != execution {
		return models.ErrExecutionRotated
	}
	execution.passthroughLifecycleMu.Lock()
	processID := execution.PassthroughProcessID
	execution.passthroughLifecycleMu.Unlock()
	if processID != "" && m.passthroughRunnerForExecution(execution).IsProcessReadyOrPending(processID) {
		return nil
	}
	progress := execution.prepareProgressRecorder
	if progress == nil {
		progress = m.newPreparationAttemptRecorder(execution.TaskID, execution.SessionID)
		if execution.PrepareResult != nil {
			progress.SeedSteps(persistedEnvironmentPrepareSteps(map[string]interface{}{
				"prepare_result": SerializePrepareResult(execution.PrepareResult),
			}))
		}
	}
	_, pt, rt, cmd, operation, err := m.passthroughAgentCommandWithPreparation(ctx, execution, profileInfo, progress)
	if err != nil {
		m.publishExecutionPrepareCompleted(execution, progress, err)
		return err
	}
	m.publishExecutionPrepareCompleted(execution, progress, nil)
	launched := false
	defer func() {
		if !launched {
			m.releaseExclusivePassthroughMCP(execution, pt.MCPStrategy)
		}
	}()

	m.logger.Info("passthrough command built",
		zap.String("session_id", execution.SessionID),
		zap.Strings("full_command", passthroughCommandForLog(execution, cmd.Args())))

	env, err := m.buildPassthroughEnv(ctx, execution, rt.RequiredEnv)
	if err != nil {
		return err
	}
	if err := m.applyPassthroughCopilotPlugins(ctx, execution, profileInfo, &cmd, env); err != nil {
		return err
	}

	if err := m.ensureLaunchSessionStillActive(ctx, execution.SessionID, executionAdmissionAgent); err != nil {
		return err
	}
	promptFlagDelivery := !pt.PromptFlag.IsEmpty() && (cmd.initialPrompt != "" || cmd.startupInput != nil)
	var promptOnDispatched, promptOnFailure func()
	if promptFlagDelivery {
		promptOnDispatched, promptOnFailure, err = m.admitPassthroughPromptFlag(ctx, execution, cmd)
		if err != nil {
			return err
		}
	}
	processInfo, err := m.startInteractiveProcess(ctx, execution, pt, env, cmd, rt.StripEnv, operation)
	if err != nil {
		if promptFlagDelivery {
			settlePassthroughInitialPrompt(execution, cmd.startupInput, nil, promptOnFailure, err)
		}
		return err
	}
	launched = true
	capturePassthroughCopilotProfile(execution, profileInfo)

	execution.passthroughLifecycleMu.Lock()
	execution.PassthroughProcessID = processInfo.ID
	execution.PassthroughStartedAt = time.Now()
	execution.passthroughLaunchUsedResume = false
	if requiresPassthroughInitialPrompt(execution, pt) {
		execution.passthroughInitialPromptProcessID = processInfo.ID
	} else {
		execution.passthroughInitialPromptProcessID = ""
	}
	execution.passthroughLifecycleMu.Unlock()
	m.observeRemotePassthrough(execution)
	if promptFlagDelivery {
		settlePassthroughInitialPrompt(execution, cmd.startupInput, promptOnDispatched, nil, nil)
	}

	m.logger.Info("passthrough session started",
		zap.String("execution_id", execution.ID),
		zap.String("task_id", execution.TaskID),
		zap.String("session_id", execution.SessionID),
		zap.String("process_id", processInfo.ID),
		zap.Strings("command", passthroughCommandForLog(execution, cmd.Args())))

	m.eventPublisher.PublishAgentctlEvent(ctx, events.AgentctlReady, execution, "")
	m.startPassthroughShell(ctx, execution, "failed to start shell for passthrough session")

	m.connectPassthroughMCPStream(execution)

	go m.autoInjectInitialPromptForInput(execution, pt, processInfo.ID, cmd.startupInput, cmd.initialPrompt)

	return nil
}

func (m *Manager) admitPassthroughPromptFlag(
	ctx context.Context,
	execution *AgentExecution,
	command passthroughCommand,
) (func(), func(), error) {
	beforeAdmission, onDispatched, onFailure, matched := execution.takeInitialPromptDispatchCallbacksForInput(command.startupInput)
	if !matched {
		return nil, nil, ErrInitialPromptInputSuperseded
	}
	// Metadata-backed startup prompts use legacy passthrough delivery. Only a
	// transient input has an ACP admission callback for its payload.
	if beforeAdmission == nil || command.startupInput == nil {
		return onDispatched, onFailure, nil
	}
	var attachments []v1.MessageAttachment
	if command.startupInput != nil {
		attachments = convertAttachments(command.startupInput.attachments)
	}
	if err := beforeAdmission(ctx, command.initialPrompt, attachments); err != nil {
		settlePassthroughInitialPrompt(execution, command.startupInput, nil, onFailure, err)
		return nil, nil, err
	}
	return onDispatched, onFailure, nil
}

// profileModel extracts the model from profile info, returning empty string if nil.
func profileModel(p *AgentProfileInfo) string {
	if p == nil {
		return ""
	}
	return p.Model
}

// effectivePassthroughModel returns the model that should be passed to the next
// passthrough launch: a model_override on the execution wins over the profile's
// model. SetSessionModel sets the override for passthrough sessions because the
// model is baked into the CLI command at launch time — there is no live channel
// to swap it, so the PTY must be relaunched with a new --model.
func effectivePassthroughModel(execution *AgentExecution, profile *AgentProfileInfo) string {
	if override := execution.metadataString(MetadataKeyModelOverride); override != "" {
		return override
	}
	return profileModel(profile)
}

// profilePermissionValues builds a permission values map from profile info.
func profilePermissionValues(p *AgentProfileInfo) map[string]bool {
	if p == nil {
		return nil
	}
	values := map[string]bool{
		"dangerously_skip_permissions": p.DangerouslySkipPermissions,
		"allow_indexing":               p.AllowIndexing,
	}
	values[agents.PermissionKeyAutoApprove] = p.AutoApprove
	return values
}

// freshPassthroughCommand resolves the agent config and profile, and builds a
// bare passthrough command with no session, resume, or prompt flags.
func (m *Manager) freshPassthroughCommand(ctx context.Context, execution *AgentExecution) (agents.PassthroughConfig, *agents.RuntimeConfig, passthroughCommand, error) {
	return m.freshPassthroughCommandWithPreparation(ctx, execution, nil)
}

func (m *Manager) freshPassthroughCommandWithPreparation(ctx context.Context, execution *AgentExecution, progress *prepareProgressRecorder) (agents.PassthroughConfig, *agents.RuntimeConfig, passthroughCommand, error) {
	resolved, err := m.resolvePassthroughAgent(ctx, execution)
	if err != nil {
		return agents.PassthroughConfig{}, nil, passthroughCommand{}, err
	}
	return m.freshPassthroughCommandForResolved(ctx, execution, resolved, progress)
}

func (m *Manager) freshPassthroughCommandForResolved(ctx context.Context, execution *AgentExecution, resolved *resolvedPassthrough, progress *prepareProgressRecorder) (agents.PassthroughConfig, *agents.RuntimeConfig, passthroughCommand, error) {
	flags, prefix, err := m.resolveProfileLaunchTokens(resolved.profile)
	if err != nil {
		return agents.PassthroughConfig{}, nil, passthroughCommand{}, err
	}
	baseCommand, err := m.passthroughBaseCommand(ctx, resolved.agentConfig, execution, resolved.profile)
	if err != nil {
		return agents.PassthroughConfig{}, nil, passthroughCommand{}, err
	}
	mcpArgs, err := m.applyPassthroughMCPWithPreparation(ctx, execution, resolved.pt, resolved.agentConfig, resolved.profile, progress)
	if err != nil {
		return agents.PassthroughConfig{}, nil, passthroughCommand{}, err
	}
	resolved.mcpOperation = mcpArgs.operation

	cmd := resolved.agent.BuildPassthroughCommand(agents.PassthroughOptions{
		Runtime:          execution.RuntimeName,
		Model:            effectivePassthroughModel(execution, resolved.profile),
		PermissionValues: profilePermissionValues(resolved.profile),
		MCPArgs:          mcpArgs.args,
		CLIFlagTokens:    flags,
		BaseCommand:      baseCommand,
	})
	if cmd.IsEmpty() {
		return agents.PassthroughConfig{}, nil, passthroughCommand{}, fmt.Errorf("passthrough command is empty for agent %s", resolved.agentID)
	}

	return resolved.pt, resolved.rt, passthroughCommand{Command: cmd, wrapper: launchwrapper.Profile(prefix)}, nil
}

func (m *Manager) freshCopilotPassthroughCommandForResolved(
	ctx context.Context,
	execution *AgentExecution,
	resolved *resolvedPassthrough,
) (passthroughCommand, error) {
	flags, prefix, err := m.resolveProfileLaunchTokens(resolved.profile)
	if err != nil {
		return passthroughCommand{}, err
	}
	baseCommand, err := m.copilotPassthroughBaseCommand(ctx, resolved.agentConfig, resolved.profile)
	if err != nil {
		return passthroughCommand{}, err
	}
	cmd := resolved.agent.BuildPassthroughCommand(agents.PassthroughOptions{
		Runtime:          execution.RuntimeName,
		Model:            effectivePassthroughModel(execution, resolved.profile),
		PermissionValues: profilePermissionValues(resolved.profile),
		CLIFlagTokens:    flags,
		BaseCommand:      baseCommand,
	})
	if cmd.IsEmpty() {
		return passthroughCommand{}, fmt.Errorf("passthrough command is empty for agent %s", resolved.agentID)
	}
	return passthroughCommand{Command: cmd, wrapper: launchwrapper.Profile(prefix)}, nil
}

func (m *Manager) resumePassthroughCommand(ctx context.Context, execution *AgentExecution, resolved *resolvedPassthrough, useResume bool) (passthroughCommand, error) {
	return m.resumePassthroughCommandWithPreparation(ctx, execution, resolved, useResume, nil)
}

func (m *Manager) resumePassthroughCommandWithPreparation(ctx context.Context, execution *AgentExecution, resolved *resolvedPassthrough, useResume bool, progress *prepareProgressRecorder) (passthroughCommand, error) {
	flags, prefix, err := m.resolveProfileLaunchTokens(resolved.profile)
	if err != nil {
		return passthroughCommand{}, err
	}
	baseCommand, err := m.passthroughBaseCommand(ctx, resolved.agentConfig, execution, resolved.profile)
	if err != nil {
		return passthroughCommand{}, err
	}
	mcpArgs, err := m.applyPassthroughMCPWithPreparation(ctx, execution, resolved.pt, resolved.agentConfig, resolved.profile, progress)
	if err != nil {
		return passthroughCommand{}, err
	}
	resolved.mcpOperation = mcpArgs.operation
	cmd := resolved.agent.BuildPassthroughCommand(agents.PassthroughOptions{
		Runtime:          execution.RuntimeName,
		Model:            effectivePassthroughModel(execution, resolved.profile),
		Resume:           useResume,
		PermissionValues: profilePermissionValues(resolved.profile),
		MCPArgs:          mcpArgs.args,
		CLIFlagTokens:    flags,
		BaseCommand:      baseCommand,
	})
	if cmd.IsEmpty() {
		return passthroughCommand{}, fmt.Errorf("passthrough resume command is empty for agent %s", resolved.agentID)
	}
	return passthroughCommand{Command: cmd, wrapper: launchwrapper.Profile(prefix)}, nil
}

func (m *Manager) openCodePassthroughCommand(
	ctx context.Context,
	agentConfig agents.Agent,
	runtime agentruntime.Runtime,
) (agents.Command, error) {
	openCode, ok := agentConfig.(*agents.OpenCodeACP)
	if !ok || m.managedRuntimeSelections == nil {
		return agents.Command{}, nil
	}
	reader, ok := m.managedRuntimeSelections.(managedruntime.OpenCodeSelectionReader)
	if !ok {
		return agents.Command{}, nil
	}
	selected, err := openCode.ResolveSelectedRuntimeWithReader(ctx, reader)
	if err != nil {
		return agents.Command{}, fmt.Errorf("resolve OpenCode interactive runtime: %w", err)
	}
	if selected.Source == managedruntime.OpenCodeSourceNative && runtime == agentruntime.RuntimeStandalone && selected.Spec.NativeBinaryOnPath() {
		_, found, err := agents.DetectOpenCodeNativeRuntime(ctx)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return agents.Command{}, errors.Join(ctxErr, err)
		}
		if err != nil {
			if fallbackErr := validateNativeOpenCodeProbeFallback(err, selected.Version); fallbackErr != nil {
				return agents.Command{}, fallbackErr
			}
			// The native binary is already selected and on PATH; a transient
			// version-probe failure must not block the interactive launch.
			m.logger.Warn("native OpenCode version probe failed; using the selected native binary",
				zap.Error(err))
		} else if !found {
			return agents.Command{}, errors.New("selected native OpenCode runtime is unavailable")
		}
		return agents.NewCommand(selected.Spec.NativeBinary), nil
	}
	return selected.Spec.InteractiveCommand(selected.Version), nil
}

func (m *Manager) newCursorPassthroughPreparationRecorder(execution *AgentExecution, resolved *resolvedPassthrough) *prepareProgressRecorder {
	if resolved == nil || !isCursorMCPAuthStrategy(resolved.pt.MCPStrategy) {
		return nil
	}
	progress := m.newPreparationAttemptRecorder(execution.TaskID, execution.SessionID)
	if execution.PrepareResult != nil {
		progress.SeedSteps(persistedEnvironmentPrepareSteps(map[string]interface{}{
			"prepare_result": SerializePrepareResult(execution.PrepareResult),
		}))
	}
	return progress
}

// ResumePassthroughSession restarts a passthrough session after backend restart.
// This is called when user reconnects to a terminal but the PTY process is no longer running.
// If the agent supports resume, it uses the resume flag to continue the last conversation.
// Otherwise, it starts a fresh CLI session with the same profile settings.
func (m *Manager) ResumePassthroughSession(ctx context.Context, sessionID string) error {
	return m.resumePassthroughSession(ctx, sessionID, "")
}

func (m *Manager) passthroughProcessMatches(execution *AgentExecution, processID string) bool {
	if execution == nil || processID == "" {
		return false
	}
	execution.passthroughLifecycleMu.Lock()
	defer execution.passthroughLifecycleMu.Unlock()
	return execution.PassthroughProcessID == processID
}

// resumePassthroughSession is the shared resume path for user reconnects and
// delayed exit recovery. expectedProcessID is set by exit recovery so an old
// callback cannot replace a process installed by a workflow reset.
func (m *Manager) resumePassthroughSession(ctx context.Context, sessionID, expectedProcessID string) error {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return fmt.Errorf("%w: %s", ErrNoExecutionForSession, sessionID)
	}
	return m.resumePassthroughExecution(ctx, execution, expectedProcessID)
}

func (m *Manager) resumePassthroughExecution(ctx context.Context, execution *AgentExecution, expectedProcessID string) error {
	sessionID := execution.SessionID
	if err := m.ensureLaunchSessionStillActive(ctx, sessionID, executionAdmissionAgent); err != nil {
		return err
	}
	// A retained passthrough worker must satisfy its selected runtime before a
	// terminal process is reused or restarted.
	if err := m.requireExecutionSelectionCompatibility(ctx, execution); err != nil {
		return err
	}

	execution.remoteInstanceLifecycleMu.Lock()
	defer execution.remoteInstanceLifecycleMu.Unlock()
	execution.passthroughLifecycleMu.Lock()
	defer execution.passthroughLifecycleMu.Unlock()
	if expectedProcessID != "" && execution.PassthroughProcessID != expectedProcessID {
		return errPassthroughProcessReplaced
	}
	current, exists := m.executionStore.Get(execution.ID)
	if !exists || current != execution {
		return models.ErrExecutionRotated
	}
	if m.hasLiveLocalPassthroughLocked(execution) {
		return nil
	}

	if isSSHPassthrough(execution) {
		snapshot, err := (&remotePassthroughRunner{execution: execution}).snapshot(ctx)
		if err != nil {
			return err
		}
		if snapshot.Status == agentctltypes.ProcessStatusRunning && snapshot.ProcessID != "" {
			if err := m.reconcileRemotePrompt(ctx, execution, *snapshot); err != nil {
				return err
			}
			execution.PassthroughProcessID = snapshot.ProcessID
			execution.PassthroughStartedAt = snapshot.StartedAt
			m.connectPassthroughServices(ctx, execution)
			m.observeRemotePassthrough(execution)
			return nil
		}
	}

	return m.launchResumedPassthroughProcess(ctx, execution)
}

// launchResumedPassthroughProcess requires both process lifecycle locks.
func (m *Manager) launchResumedPassthroughProcess(ctx context.Context, execution *AgentExecution) error {
	release, err := m.executionPolicy.Admit(executionPolicyType(execution))
	if err != nil {
		return err
	}
	defer release()
	sessionID := execution.SessionID
	resolved, err := m.resolvePassthroughAgent(ctx, execution)
	if err != nil {
		return err
	}

	interactiveRunner := m.passthroughRunnerForExecution(execution)
	if interactiveRunner == nil {
		return fmt.Errorf("interactive runner not available")
	}

	// A previously rejected provider resume must start fresh on reconnect.
	useResume := !execution.passthroughResumeFailed
	progress := m.newCursorPassthroughPreparationRecorder(execution, resolved)
	cmd, err := m.resumePassthroughCommandWithPreparation(ctx, execution, resolved, useResume, progress)
	if err != nil {
		if progress != nil {
			m.publishExecutionPrepareCompleted(execution, progress, err)
		}
		return err
	}
	if progress != nil {
		m.publishExecutionPrepareCompleted(execution, progress, nil)
	}

	launched := false
	defer func() {
		if !launched {
			m.releaseExclusivePassthroughMCP(execution, resolved.pt.MCPStrategy)
		}
	}()

	m.logger.Info("resuming passthrough session",
		zap.String("session_id", sessionID),
		zap.String("execution_id", execution.ID),
		zap.Bool("use_resume", useResume),
		zap.Strings("command", passthroughCommandForLog(execution, cmd.Args())))

	env, err := m.buildPassthroughEnv(ctx, execution, resolved.rt.RequiredEnv)
	if err != nil {
		return err
	}
	if err := m.applyPassthroughCopilotPlugins(ctx, execution, resolved.profile, &cmd, env); err != nil {
		return err
	}

	// Always use immediate start on resume — the terminal WebSocket is already connected,
	// so we don't need to wait for a resize to get exact dimensions. The first resize
	// from the terminal will correct the dimensions. Without this, TUI apps that use
	// WaitForTerminal would never start because the frontend may not send resizes
	// to a process it doesn't know about yet.
	startReq := buildInteractiveStartRequest(sessionID, execution, resolved.pt, env, cmd, resolved.rt.StripEnv, true)

	if err := m.ensureLaunchSessionStillActive(ctx, sessionID, executionAdmissionAgent); err != nil {
		return err
	}
	processInfo, err := m.startPassthroughWithMCP(ctx, execution, interactiveRunner, startReq, resolved.mcpOperation)
	if err != nil {
		return fmt.Errorf("failed to start passthrough session: %w", err)
	}
	launched = true
	capturePassthroughCopilotProfile(execution, resolved.profile)

	execution.PassthroughStartedAt = time.Now()
	// Must precede PassthroughProcessID: handlePassthroughStatus reads
	// passthroughLaunchUsedResume synchronously once the process ID is visible
	// (the ID is what routes a status update to this execution), so the flag has
	// to be set before the process can exit and publish a status.
	execution.passthroughLaunchUsedResume = useResume
	execution.passthroughInitialPromptProcessID = ""
	execution.PassthroughProcessID = processInfo.ID

	m.observeRemotePassthrough(execution)

	m.logger.Info("passthrough session resumed",
		zap.String("session_id", sessionID),
		zap.String("execution_id", execution.ID),
		zap.String("process_id", processInfo.ID))

	m.connectPassthroughServices(ctx, execution)

	return nil
}

// handlePassthroughTurnComplete is called when turn detection fires for a passthrough session.
// This marks the execution as ready for follow-up prompts when the agent finishes processing.
// A process can be replaced while its idle timer callback is already queued;
// reject that stale callback so it cannot mark the replacement execution ready
// and suppress the replacement process's real completion event.
func (m *Manager) handlePassthroughTurnComplete(sessionID, processID string) {
	m.handlePassthroughTurnCompleteAfter(sessionID, processID, 0)
}

func (m *Manager) handlePassthroughTurnCompleteAfter(sessionID, processID string, sequence uint64) {
	execution := m.passthroughTurnCompleteExecution(sessionID, processID, sequence)
	if execution == nil {
		return
	}
	// Mark execution as ready for follow-up prompts
	// This publishes AgentReady event to notify subscribers
	if err := m.MarkReady(execution.ID); err != nil {
		m.logger.Error("failed to mark execution as ready after passthrough turn complete",
			zap.String("execution_id", execution.ID),
			zap.Error(err))
	}
}

// handlePassthroughOutput handles output from a passthrough process and publishes it to the event bus.
// This is called when running in standalone mode without a WorkspaceTracker.
func (m *Manager) handlePassthroughOutput(output *agentctltypes.ProcessOutput) {
	if output == nil {
		return
	}

	execution, exists := m.executionStore.GetBySessionID(output.SessionID)
	if !exists {
		m.logger.Debug("passthrough output for unknown session",
			zap.String("session_id", output.SessionID))
		return
	}

	// Convert to agentctl client type for event publisher
	clientOutput := &agentctl.ProcessOutput{
		SessionID: output.SessionID,
		ProcessID: output.ProcessID,
		Kind:      output.Kind,
		Stream:    output.Stream,
		Data:      output.Data,
		Timestamp: output.Timestamp,
	}

	m.eventPublisher.PublishProcessOutput(execution, clientOutput)
}

// handlePassthroughStatus handles status updates from a passthrough process and publishes to the event bus.
// This is called when running in standalone mode without a WorkspaceTracker.
// When the process exits while a WebSocket is connected, it attempts auto-restart with rate limiting.
func (m *Manager) handlePassthroughStatus(status *agentctltypes.ProcessStatusUpdate) {
	if status == nil {
		return
	}

	execution, exists := m.executionStore.GetBySessionID(status.SessionID)
	if !exists {
		m.logger.Debug("passthrough status for unknown session",
			zap.String("session_id", status.SessionID))
		return
	}

	m.handlePassthroughStatusForExecution(execution, status)
}

// handlePassthroughExit handles auto-restart logic when a passthrough process exits.
// This function is called asynchronously to allow the old process to be cleaned up first.
// startedAt and usedResume are snapshots of the matching execution fields taken
// synchronously at the call site — passed in rather than re-read here to avoid
// racing with the next launch's writes to those fields.
func (m *Manager) handlePassthroughExit(execution *AgentExecution, status *agentctltypes.ProcessStatusUpdate, startedAt time.Time, usedResume bool) {
	const restartDelay = 500 * time.Millisecond
	const cleanupDelay = 100 * time.Millisecond // Wait for old process cleanup
	// fastFailWindow is short enough to catch launch-time failures (bad CLI
	// flag, missing binary, immediate auth rejection) but long enough that a
	// healthy agent that does any startup work won't be mistaken for one.
	const fastFailWindow = 2 * time.Second

	sessionID := execution.SessionID

	if m.IsShuttingDown() {
		m.logger.Debug("skipping passthrough auto-restart during shutdown",
			zap.String("session_id", sessionID))
		return
	}

	if !m.passthroughProcessMatches(execution, status.ProcessID) {
		m.logger.Debug("skipping stale passthrough auto-restart",
			zap.String("session_id", sessionID),
			zap.String("exited_process_id", status.ProcessID))
		return
	}

	// Wait a bit for the old process to be cleaned up from the process map
	time.Sleep(cleanupDelay)

	// Shutdown may have started during cleanupDelay; re-check before emitting
	// the "attempting auto-restart" log and the terminal banner, which would
	// otherwise mislead the user during a clean shutdown.
	if m.IsShuttingDown() {
		m.logger.Debug("skipping passthrough auto-restart during shutdown",
			zap.String("session_id", sessionID))
		return
	}

	if !m.passthroughProcessMatches(execution, status.ProcessID) {
		m.logger.Debug("skipping stale passthrough auto-restart after cleanup",
			zap.String("session_id", sessionID),
			zap.String("exited_process_id", status.ProcessID))
		return
	}

	interactiveRunner := m.passthroughRunnerForExecution(execution)
	if interactiveRunner == nil {
		m.logger.Debug("no interactive runner available for auto-restart",
			zap.String("session_id", sessionID))
		return
	}

	// Check if WebSocket is still connected (use session-level tracking which survives process deletion)
	if !interactiveRunner.HasActiveWebSocketBySession(sessionID) {
		m.logger.Debug("no active WebSocket, skipping auto-restart",
			zap.String("session_id", sessionID))
		return
	}

	exitCode := passthroughExitCode(status)

	// Use the exit timestamp from the status event (set when the child
	// actually exited), not time.Now() — the cleanupDelay sleep and goroutine
	// hops above would otherwise inflate the measured uptime by ~100 ms.
	exitedAt := status.Timestamp
	if exitedAt.IsZero() {
		exitedAt = time.Now()
	}

	// Fast-fail short-circuit: a non-zero exit shortly after start almost
	// always means the launch itself was wrong (bad CLI flag, missing binary,
	// auth failure). Restarting just thrashes — the next run hits the same
	// failure at the same speed. Surface the failure to the user instead.
	if isFastFailExit(startedAt, exitedAt, exitCode, fastFailWindow) {
		uptime := exitedAt.Sub(startedAt)
		// If the failed launch was a resume (e.g. `--resume <id>` or `-c`),
		// the most likely cause is a stale conversation ID after a backend
		// restart — "No conversation found to continue". Retry once with a
		// fresh command (no resume flag) before giving up.
		if usedResume {
			// Resume-failed flags have already been flipped synchronously in
			// handlePassthroughStatus so any concurrent WS reconnect that
			// races this goroutine sees the new values immediately.
			m.attemptResumeFallbackForProcess(execution, interactiveRunner, sessionID, status.ProcessID, exitCode, uptime)
			return
		}
		m.notifyFastFailExit(interactiveRunner, sessionID, uptime, exitCode, fastFailWindow)
		return
	}

	m.attemptPassthroughRestartForProcess(execution, interactiveRunner, sessionID, status.ProcessID, exitCode, restartDelay)
}

// attemptResumeFallback recovers from a fast-failed resume launch by relaunching
// once with a fresh command (no resume flag). This handles the common case where
// the local CLI's conversation history is gone after a backend restart and
// `claude -c` / `claude --resume <id>` exits with "No conversation found to
// continue". On a successful fallback the user keeps a working session; on
// continued failure we surface the existing red banner so they can fix their
// profile.
func (m *Manager) attemptResumeFallback(execution *AgentExecution, runner executionPassthroughRunner, sessionID string, exitCode int, uptime time.Duration) {
	m.attemptResumeFallbackForProcess(execution, runner, sessionID, "", exitCode, uptime)
}

func (m *Manager) attemptResumeFallbackForProcess(execution *AgentExecution, runner executionPassthroughRunner, sessionID, expectedProcessID string, exitCode int, uptime time.Duration) {
	execution.passthroughLifecycleMu.Lock()
	defer execution.passthroughLifecycleMu.Unlock()
	if expectedProcessID != "" && execution.PassthroughProcessID != expectedProcessID {
		m.logger.Debug("skipping stale passthrough resume fallback",
			zap.String("session_id", sessionID),
			zap.String("exited_process_id", expectedProcessID))
		return
	}

	m.logger.Info("passthrough resume launch fast-failed, retrying without resume flag",
		zap.String("session_id", sessionID),
		zap.String("execution_id", execution.ID),
		zap.Int("exit_code", exitCode),
		zap.Duration("uptime", uptime))

	if m.IsShuttingDown() {
		m.logger.Debug("skipping passthrough resume fallback during shutdown",
			zap.String("session_id", sessionID))
		return
	}
	if !runner.HasActiveWebSocketBySession(sessionID) {
		m.logger.Debug("no active WebSocket, skipping passthrough resume fallback",
			zap.String("session_id", sessionID))
		return
	}

	banner := "\r\n\x1b[33m[No prior conversation to resume — starting a fresh session...]\x1b[0m\r\n"
	if err := runner.WriteToDirectOutputBySession(sessionID, []byte(banner)); err != nil {
		m.logger.Debug("failed to write resume-fallback banner to terminal",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}

	ctx := context.Background()
	resolved, err := m.resolvePassthroughAgent(ctx, execution)
	if err != nil {
		m.notifyFallbackInfrastructureFailure(runner, sessionID, "resolve fresh command", err)
		return
	}
	pt, rt, cmd, err := m.freshPassthroughCommandForResolved(ctx, execution, resolved, nil)
	if err != nil {
		m.notifyFallbackInfrastructureFailure(runner, sessionID, "build fresh command", err)
		return
	}

	env, err := m.buildPassthroughEnv(ctx, execution, rt.RequiredEnv)
	if err != nil {
		m.notifyFallbackInfrastructureFailure(runner, sessionID, "resolve profile environment", err)
		return
	}
	if err := m.applyPassthroughCopilotPlugins(ctx, execution, resolved.profile, &cmd, env); err != nil {
		m.notifyFallbackInfrastructureFailure(runner, sessionID, "prepare copilot profile plugins", err)
		return
	}
	if pt.PromptFlag.IsEmpty() {
		cmd.initialPrompt, err = m.preparePassthroughCommentPrompt(ctx, execution, getTaskDescriptionFromMetadata(execution))
		if err != nil {
			m.notifyFallbackInfrastructureFailure(runner, sessionID, "prepare initial comment files", err)
			return
		}
	}
	startReq := buildInteractiveStartRequest(sessionID, execution, pt, env, cmd, rt.StripEnv, true)
	startReq.InitialPromptChunks = passthroughInitialPromptChunks(passthroughPromptText(execution, cmd.initialPrompt), pt)

	processInfo, err := m.startPassthroughWithMCP(ctx, execution, runner, startReq, resolved.mcpOperation)
	if err != nil {
		m.notifyFallbackInfrastructureFailure(runner, sessionID, "start fresh process", err)
		return
	}
	capturePassthroughCopilotProfile(execution, resolved.profile)

	execution.PassthroughStartedAt = time.Now()
	execution.passthroughLaunchUsedResume = false
	execution.PassthroughProcessID = processInfo.ID
	if requiresPassthroughInitialPrompt(execution, pt) {
		execution.passthroughInitialPromptProcessID = processInfo.ID
	} else {
		execution.passthroughInitialPromptProcessID = ""
	}

	m.observeRemotePassthrough(execution)

	if runner.ConnectSessionWebSocket(processInfo.ID) {
		m.logger.Info("passthrough resume fallback succeeded",
			zap.String("session_id", sessionID),
			zap.String("execution_id", execution.ID),
			zap.String("new_process_id", processInfo.ID))
	} else {
		m.logger.Warn("passthrough resume fallback started but failed to reconnect WebSocket",
			zap.String("session_id", sessionID),
			zap.String("new_process_id", processInfo.ID))
	}

	m.connectPassthroughServices(ctx, execution)

	// Fallback path is a fresh session (no --resume) — re-inject the prompt.
	go m.autoInjectInitialPrompt(execution, pt, processInfo.ID, cmd.initialPrompt)
}

func (m *Manager) connectPassthroughServices(ctx context.Context, execution *AgentExecution) {
	// Restore shell, workspace and MCP streams after passthrough startup or reuse.
	m.startPassthroughShell(ctx, execution, "failed to start shell for resumed passthrough session")
	client, releaseClient := execution.AcquireAgentCtlClient()
	hasAgentStream := client != nil && client.HasAgentStream()
	releaseClient()
	if m.streamManager != nil && client != nil && execution.GetWorkspaceStream() == nil {
		m.streamManager.ConnectWorkspaceStream(execution, nil)
	}
	if m.streamManager != nil && client != nil && !hasAgentStream {
		m.streamManager.ConnectMCPStream(execution)
	}

}

// attemptPassthroughRestart announces the restart on the terminal, waits the
// restart delay, re-checks shutdown/WebSocket, and resumes the session.
// Reconnects the existing WebSocket to the new process on success.
func (m *Manager) attemptPassthroughRestart(execution *AgentExecution, runner executionPassthroughRunner, sessionID string, exitCode int, restartDelay time.Duration) {
	m.attemptPassthroughRestartForProcess(execution, runner, sessionID, "", exitCode, restartDelay)
}

func (m *Manager) attemptPassthroughRestartForProcess(execution *AgentExecution, runner executionPassthroughRunner, sessionID, expectedProcessID string, exitCode int, restartDelay time.Duration) {
	if expectedProcessID != "" && !m.passthroughProcessMatches(execution, expectedProcessID) {
		m.logger.Debug("skipping stale passthrough restart",
			zap.String("session_id", sessionID),
			zap.String("exited_process_id", expectedProcessID))
		return
	}

	m.logger.Info("passthrough process exited with active WebSocket, attempting auto-restart",
		zap.String("session_id", sessionID),
		zap.Int("exit_code", exitCode))

	restartMsg := "\r\n\x1b[33m[Agent exited. Restarting...]\x1b[0m\r\n"
	if err := runner.WriteToDirectOutputBySession(sessionID, []byte(restartMsg)); err != nil {
		m.logger.Debug("failed to write restart message to terminal",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}

	time.Sleep(restartDelay)

	// Shutdown may have started during the sleep; re-check before touching
	// state that the teardown is racing to remove.
	if m.IsShuttingDown() {
		m.logger.Debug("skipping passthrough auto-restart during shutdown",
			zap.String("session_id", sessionID))
		return
	}

	if !runner.HasActiveWebSocketBySession(sessionID) {
		m.logger.Debug("WebSocket disconnected during restart delay, aborting",
			zap.String("session_id", sessionID))
		return
	}

	if err := m.resumePassthroughSession(context.Background(), sessionID, expectedProcessID); err != nil {
		if errors.Is(err, errPassthroughProcessReplaced) {
			m.logger.Debug("skipping stale passthrough restart after process replacement",
				zap.String("session_id", sessionID),
				zap.String("exited_process_id", expectedProcessID))
			return
		}
		m.logger.Error("failed to auto-restart passthrough session",
			zap.String("session_id", sessionID),
			zap.Error(err))

		errorMsg := fmt.Sprintf("\r\n\x1b[31m[Restart failed: %s]\x1b[0m\r\n", err.Error())
		if writeErr := runner.WriteToDirectOutputBySession(sessionID, []byte(errorMsg)); writeErr != nil {
			m.logger.Debug("failed to write restart error message to terminal",
				zap.String("session_id", sessionID),
				zap.Error(writeErr))
		}
		return
	}

	if runner.ConnectSessionWebSocket(execution.PassthroughProcessID) {
		m.logger.Info("passthrough session auto-restarted and reconnected WebSocket",
			zap.String("session_id", sessionID),
			zap.String("new_process_id", execution.PassthroughProcessID))
	} else {
		m.logger.Warn("passthrough session restarted but failed to reconnect WebSocket",
			zap.String("session_id", sessionID),
			zap.String("new_process_id", execution.PassthroughProcessID))
	}
}

// notifyFallbackInfrastructureFailure surfaces an attemptResumeFallback
// failure that originated from kandev's own machinery (could not build the
// fresh command, could not start the new process) rather than from the
// agent CLI itself. The existing fast-fail banner blames a "bad CLI flag,
// missing binary, or auth failure" — wrong copy for these paths, which
// the user can't fix by editing their profile.
func (m *Manager) notifyFallbackInfrastructureFailure(runner executionPassthroughRunner, sessionID, stage string, err error) {
	m.logger.Error("passthrough resume fallback failed",
		zap.String("session_id", sessionID),
		zap.String("stage", stage),
		zap.Error(err))
	failMsg := fmt.Sprintf("\r\n\x1b[31m[Resume fallback failed: could not %s — %s. Please reconnect to retry.]\x1b[0m\r\n",
		stage, err.Error())
	if writeErr := runner.WriteToDirectOutputBySession(sessionID, []byte(failMsg)); writeErr != nil {
		m.logger.Debug("failed to write resume-fallback infra-failure banner to terminal",
			zap.String("session_id", sessionID),
			zap.Error(writeErr))
	}
}

// notifyFastFailExit logs the fast-fail decision and writes a one-shot
// banner to the terminal explaining why the auto-restart was skipped.
// uptime is the measured process lifetime (status timestamp minus start
// time), pre-computed by the caller so the log reflects true child uptime.
func (m *Manager) notifyFastFailExit(runner executionPassthroughRunner, sessionID string, uptime time.Duration, exitCode int, window time.Duration) {
	m.logger.Warn("passthrough process exited fast with non-zero code, skipping auto-restart",
		zap.String("session_id", sessionID),
		zap.Int("exit_code", exitCode),
		zap.Duration("uptime", uptime))
	failMsg := fmt.Sprintf("\r\n\x1b[31m[Agent exited (code %d) within %s. Likely cause: bad CLI flag, missing binary, or auth failure. Edit your profile and reconnect to retry.]\x1b[0m\r\n",
		exitCode, window)
	if err := runner.WriteToDirectOutputBySession(sessionID, []byte(failMsg)); err != nil {
		m.logger.Debug("failed to write fast-fail message to terminal",
			zap.String("session_id", sessionID),
			zap.Error(err))
	}
}

// passthroughExitCode unpacks the exit code from a process status update,
// treating an absent code as a clean exit.
func passthroughExitCode(status *agentctltypes.ProcessStatusUpdate) int {
	if status.ExitCode == nil {
		return 0
	}
	return *status.ExitCode
}

// isFastFailExit reports whether a passthrough process exit looks like a
// launch failure rather than a runtime exit worth restarting. A zero start
// time disables the check (e.g. recovered executions where the start time
// is unknown), so the legacy restart path remains the default. exitedAt is
// the wall-clock time the process actually exited (status.Timestamp), kept
// distinct from time.Now() so the cleanupDelay sleep above the call site
// doesn't shrink the effective window.
func isFastFailExit(startedAt, exitedAt time.Time, exitCode int, window time.Duration) bool {
	if exitCode == 0 || startedAt.IsZero() {
		return false
	}
	return exitedAt.Sub(startedAt) < window
}

// passthroughRunner is the minimal seam autoInjectInitialPrompt needs from
// *process.InteractiveRunner. Defined as an interface so tests can supply a
// fake runner without spinning up a real PTY subprocess.
type passthroughRunner interface {
	WaitForFirstIdle(ctx context.Context, processID string) error
	WriteStdin(processID string, data string) error
}

func requiresPassthroughInitialPrompt(execution *AgentExecution, pt agents.PassthroughConfig) bool {
	if !pt.PromptFlag.IsEmpty() {
		return false
	}
	if input := execution.initialPromptInput.Load(); input != nil {
		return input.taskDescription != "" || len(input.attachments) > 0
	}
	return getTaskDescriptionFromMetadata(execution) != ""
}

// claimPassthroughInitialPrompt verifies that this goroutine is still
// associated with the active PTY process before proceeding with injection.
// startPassthroughSession pre-sets the marker; this check deliberately does
// not claim a marker for a replacement process.
func claimPassthroughInitialPrompt(execution *AgentExecution, processID string) bool {
	execution.passthroughLifecycleMu.Lock()
	defer execution.passthroughLifecycleMu.Unlock()
	if execution.PassthroughProcessID != processID || execution.passthroughInitialPromptProcessID != processID {
		return false
	}
	return true
}

func clearPassthroughInitialPrompt(execution *AgentExecution, processID string) {
	execution.passthroughLifecycleMu.Lock()
	defer execution.passthroughLifecycleMu.Unlock()
	if isSSHPassthrough(execution) && remotePassthroughRecordFor(execution).InitialPromptState == remotePromptUncertain {
		return
	}
	if execution.passthroughInitialPromptProcessID == processID {
		execution.passthroughInitialPromptProcessID = ""
	}
}

// autoInjectInitialPrompt writes the task description to PTY stdin once a
// passthrough agent without a PromptFlag is idle (ready for input). Called from
// startPassthroughSession and attemptResumeFallback only — never from
// ResumePassthroughSession (would duplicate the prompt in agent history).
func (m *Manager) autoInjectInitialPrompt(execution *AgentExecution, pt agents.PassthroughConfig, processID string, prompt ...string) {
	m.autoInjectInitialPromptForInput(execution, pt, processID, nil, prompt...)
}

func (m *Manager) autoInjectInitialPromptForInput(
	execution *AgentExecution,
	pt agents.PassthroughConfig,
	processID string,
	startupInput *initialPromptInput,
	prompt ...string,
) {
	runner := m.passthroughRunnerForExecution(execution)
	if runner == nil {
		return
	}
	var selectedPrompt string
	if len(prompt) > 0 {
		selectedPrompt = prompt[0]
	}
	if remote, ok := runner.(*remotePassthroughRunner); ok {
		count := passthroughInitialPromptChunks(passthroughPromptText(execution, selectedPrompt), pt)
		m.autoInjectInitialPromptWithInput(
			&remoteInitialPromptRunner{remotePassthroughRunner: remote, manager: m, count: count},
			execution, pt, processID, startupInput, selectedPrompt,
		)
		return
	}
	m.autoInjectInitialPromptWithInput(runner, execution, pt, processID, startupInput, selectedPrompt)
}

// autoInjectInitialPromptWith is the testable inner of autoInjectInitialPrompt,
// taking a runner seam so unit tests can avoid spawning a real PTY.
func (m *Manager) autoInjectInitialPromptWith(runner passthroughRunner, execution *AgentExecution, pt agents.PassthroughConfig, processID string, prompt ...string) {
	m.autoInjectInitialPromptWithInput(runner, execution, pt, processID, nil, prompt...)
}

func (m *Manager) autoInjectInitialPromptWithInput(
	runner passthroughRunner,
	execution *AgentExecution,
	pt agents.PassthroughConfig,
	processID string,
	startupInput *initialPromptInput,
	prompt ...string,
) {
	if !pt.PromptFlag.IsEmpty() {
		// The agent already received the prompt as a CLI flag — no stdin
		// delivery. This mirrors promptForPassthroughCommand, which only
		// passes the prompt to BuildPassthroughCommand when a PromptFlag
		// exists; the two no-flag cases (built-in AutoInjectPrompt agents
		// and custom TUI agents) both land here for stdin delivery.
		return
	}
	description := passthroughPromptText(execution, prompt...)
	if description == "" {
		// Nothing to inject (e.g. a non-LLM TUI tool with no task
		// description). Generic passthrough tools launched without a task
		// take this exit and never receive spurious stdin.
		return
	}
	if processID == "" {
		m.logger.Warn("autoInjectInitialPrompt called without passthrough process",
			zap.String("execution_id", execution.ID))
		return
	}
	if !claimPassthroughInitialPrompt(execution, processID) {
		return
	}
	defer clearPassthroughInitialPrompt(execution, processID)
	beforeAdmission, onDispatched, onFailure, matched := execution.takeInitialPromptDispatchCallbacksForInput(startupInput)
	if !matched {
		m.logger.Warn("initial passthrough prompt was superseded before admission",
			zap.String("execution_id", execution.ID), zap.String("process_id", processID))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	err := m.writePassthroughPrompt(ctx, runner, execution, pt, processID, description, func(admissionCtx context.Context) error {
		// Metadata-backed prompts keep the legacy passthrough startup contract.
		if startupInput == nil {
			return nil
		}
		if execution.initialPromptInput.Load() != startupInput {
			return ErrInitialPromptInputSuperseded
		}
		if beforeAdmission == nil {
			return nil
		}
		var attachments []v1.MessageAttachment
		if startupInput != nil {
			attachments = convertAttachments(startupInput.attachments)
		}
		return beforeAdmission(admissionCtx, description, attachments)
	})
	if err != nil {
		m.logger.Warn("failed to deliver initial passthrough prompt", zap.String("process_id", processID), zap.Error(err))
		if errors.Is(err, errPassthroughPromptDelivery) {
			attemptID := ""
			if startupInput != nil {
				attemptID = startupInput.attemptID
			}
			m.markPassthroughInitialPromptFailed(execution, processID, startupInput, attemptID, err)
		}
		settlePassthroughInitialPrompt(execution, startupInput, nil, onFailure, err)
		return
	}
	settlePassthroughInitialPrompt(execution, startupInput, onDispatched, nil, nil)
}

func (m *Manager) markPassthroughInitialPromptFailed(
	execution *AgentExecution,
	processID string,
	input *initialPromptInput,
	attemptID string,
	err error,
) {
	execution.initialPromptInputMu.Lock()
	if execution.initialPromptInput.Load() != input {
		execution.initialPromptInputMu.Unlock()
		return
	}
	execution.passthroughLifecycleMu.Lock()
	if execution.PassthroughProcessID != processID {
		execution.passthroughLifecycleMu.Unlock()
		execution.initialPromptInputMu.Unlock()
		return
	}
	if m.IsShuttingDown() {
		execution.passthroughLifecycleMu.Unlock()
		execution.initialPromptInputMu.Unlock()
		if stopErr := m.markStoppedDuringShutdown(execution, 1, err.Error(), execution.promptTurnIDSnapshot()); stopErr != nil {
			m.logger.Warn("failed to mark passthrough prompt as stopped",
				zap.String("execution_id", execution.ID), zap.Error(stopErr))
		}
		return
	}
	status, applied := m.applyCompletionStatus(execution, 1, err.Error())
	execution.passthroughLifecycleMu.Unlock()
	execution.initialPromptInputMu.Unlock()
	if !applied {
		return
	}
	execution.EndSessionSpan()
	m.persistExecutorRunning(context.Background(), execution)
	m.releaseActivity(executionActivityKey(execution.ID))
	m.logger.Info("execution completed",
		zap.String("execution_id", execution.ID), zap.Int("exit_code", 1), zap.String("status", string(status)))
	m.eventPublisher.PublishAgentEvent(WithResumeAttemptID(context.Background(), attemptID), events.AgentFailed, execution)
}

// A native resume command restores history. The new Office prompt must reach
// the resumed terminal through stdin, even for agents with a fresh-launch prompt flag.
func (m *Manager) dispatchPassthroughOfficeWake(ctx context.Context, execution *AgentExecution, wake *string) error {
	resolved, err := m.resolvePassthroughAgent(ctx, execution)
	if err != nil {
		return err
	}
	prompt, err := m.preparePassthroughCommentPrompt(ctx, execution, *wake)
	if err != nil {
		return err
	}
	runner := m.passthroughRunnerForExecution(execution)
	if runner == nil {
		return errors.New("interactive runner not available")
	}
	execution.passthroughLifecycleMu.Lock()
	processID := execution.PassthroughProcessID
	execution.passthroughLifecycleMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err := m.writePassthroughPrompt(ctx, runner, execution, resolved.pt, processID, prompt, nil); err != nil {
		return err
	}
	execution.officeWakePrompt.CompareAndSwap(wake, nil)
	return nil
}

func (m *Manager) writePassthroughPrompt(
	ctx context.Context,
	runner passthroughRunner,
	execution *AgentExecution,
	pt agents.PassthroughConfig,
	processID, description string,
	beforeAdmission func(context.Context) error,
) error {
	if err := runner.WaitForFirstIdle(ctx, processID); err != nil {
		return fmt.Errorf("%w: wait for passthrough input: %w", errPassthroughPromptDelivery, err)
	}
	if !m.passthroughProcessMatches(execution, processID) {
		return errPassthroughProcessReplaced
	}
	if m.IsShuttingDown() {
		return context.Canceled
	}
	if beforeAdmission != nil {
		if err := beforeAdmission(ctx); err != nil {
			return err
		}
	}
	// Mark RUNNING before the chunk loop so a composer/message.add fired during
	// the inter-chunk SubmitDelay window (150ms for Claude) is blocked by
	// checkSessionPromptable instead of racing into the same PTY mid-submit.
	if err := m.MarkPassthroughRunningWithContext(ctx, execution.SessionID); err != nil {
		m.logger.Warn("failed to mark passthrough as running before auto-inject",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID),
			zap.Error(err))
	}
	for _, chunk := range agents.PlanPassthroughStdinChunks(description, pt) {
		if err := waitPassthroughChunkDelay(ctx, chunk.DelayBefore); err != nil {
			return fmt.Errorf("%w: wait between passthrough prompt chunks: %w", errPassthroughPromptDelivery, err)
		}
		if err := runner.WriteStdin(processID, chunk.Data); err != nil {
			return fmt.Errorf("%w: write passthrough prompt: %w", errPassthroughPromptDelivery, err)
		}
	}
	m.logger.Info("autoInjectInitialPrompt wrote task description to PTY",
		zap.String("execution_id", execution.ID),
		zap.String("process_id", processID),
		zap.Int("description_len", len(description)))
	return nil
}

func settlePassthroughInitialPrompt(
	execution *AgentExecution,
	input *initialPromptInput,
	onDispatched, onFailure func(),
	dispatchErr error,
) {
	if dispatchErr != nil {
		if onFailure != nil {
			onFailure()
		}
		return
	}
	if onDispatched != nil {
		onDispatched()
	}
	if input != nil {
		execution.initialPromptInput.CompareAndSwap(input, nil)
	}
}

func waitPassthroughChunkDelay(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// ResolvePassthroughConfig returns the PassthroughConfig for a session's agent.
// Used by callers outside this package (e.g. orchestrator) that need the submit
// sequence to write to PTY stdin.
func (m *Manager) ResolvePassthroughConfig(ctx context.Context, sessionID string) (agents.PassthroughConfig, error) {
	execution, exists := m.executionStore.GetBySessionID(sessionID)
	if !exists {
		return agents.PassthroughConfig{}, fmt.Errorf("no execution for session %q", sessionID)
	}
	resolved, err := m.resolvePassthroughAgent(ctx, execution)
	if err != nil {
		return agents.PassthroughConfig{}, err
	}
	return resolved.pt, nil
}

// GetInteractiveRunner returns the interactive runner for passthrough mode.
// Returns nil if the runtime is not available or doesn't support passthrough.
func (m *Manager) GetInteractiveRunner() *process.InteractiveRunner {
	if m.executorRegistry == nil {
		return nil
	}
	standaloneRT, err := m.executorRegistry.GetBackend(executor.NameStandalone)
	if err != nil {
		return nil
	}
	return standaloneRT.GetInteractiveRunner()
}
