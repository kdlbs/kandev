package utility

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agent/antigravityruntime"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	acpclient "github.com/kandev/kandev/internal/agentctl/server/acp"
	"github.com/kandev/kandev/internal/agentctl/sessionmodel"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/acpprovider"
	"github.com/kandev/kandev/internal/common/launchwrapper"
	"github.com/kandev/kandev/internal/common/npmresolution"
	"github.com/kandev/kandev/internal/common/taskmemory"
	"go.uber.org/zap"
)

const (
	openCodeCommand       = "opencode"
	openCodeACPSubcommand = "acp"
	kandevAgentGuardPath  = "/usr/local/bin/kandev-agent-guard"

	acpCommandTerminateGrace = 250 * time.Millisecond
	acpCommandForceKillGrace = 500 * time.Millisecond
	acpCommandPollInterval   = 25 * time.Millisecond
	acpProbeConfigWait       = 1 * time.Second
)

// ACPInferenceExecutor executes one-shot prompts using the ACP protocol.
// It spawns a new agent process, performs the ACP handshake, sends the prompt,
// collects the response, and tears down the process.
type ACPInferenceExecutor struct {
	logger      *zap.Logger
	preparation *managedRuntimePreparationState
}

// NewACPInferenceExecutor creates a new ACP inference executor.
func NewACPInferenceExecutor(logger *zap.Logger, preparation ...*managedRuntimePreparationState) *ACPInferenceExecutor {
	state := newManagedRuntimePreparationState()
	if len(preparation) != 0 && preparation[0] != nil {
		state = preparation[0]
	}
	return &ACPInferenceExecutor{logger: logger, preparation: state}
}

// Execute runs a one-shot prompt using the ACP protocol.
func (e *ACPInferenceExecutor) Execute(ctx context.Context, req *PromptRequest) (*PromptResponse, error) {
	if req.InferenceConfig == nil {
		return &PromptResponse{Success: false, Error: "inference config is required"}, nil
	}

	cfg := req.InferenceConfig
	if len(cfg.Command) == 0 {
		return &PromptResponse{Success: false, Error: "inference command is empty"}, nil
	}

	workDir := cfg.WorkDir
	if workDir == "" {
		return &PromptResponse{Success: false, Error: "work_dir is required for ACP inference"}, nil
	}
	model, modelConfigOptions, _ := acpcompat.MigrateCursorModel(req.AgentID, req.Model, nil)
	resolvedCmd, cmdErr := resolveSpawnCommandContext(ctx, req.AgentID, cfg)
	if cmdErr != "" {
		return &PromptResponse{Success: false, Error: cmdErr}, nil
	}

	startTime := time.Now()

	// Build command with model flag
	args := buildACPCommand(cfg, model)

	e.logger.Info("starting ACP inference",
		zap.String("agent_id", req.AgentID),
		zap.String("model", model))

	env := sanitizeACPEnvForAgent(req.AgentID, cfg)
	env, envErr := prepareAntigravityUtilityEnv(ctx, req.AgentID, cfg, env)
	if envErr != nil {
		return &PromptResponse{Success: false, Error: envErr.Error()}, nil
	}
	args, prepareErr := prepareACPLaunch(cfg, req.AgentID, resolvedCmd, args, env)
	if prepareErr != nil {
		return &PromptResponse{Success: false, Error: prepareErr.Error()}, nil
	}
	resolvedCmd, cmdArgs := args[0], args[1:]
	// Use resolvedCmd (not args[0]) so the executable name the taint tracker
	// sees is an allow-list literal, a validated command prefix, or the
	// operator-registered command resolveSpawnCommand documents.
	//nolint:gosec // resolvedCmd is an allow-list literal, a validated prefix, or an operator-registered command
	cmd := exec.CommandContext(ctx, resolvedCmd, cmdArgs...)
	cmd.Dir = workDir
	cmd.Env = env
	configureACPCommand(cmd, e.logger)

	// Same reasoning as the probe: without this the child's own account of why
	// it died is discarded.
	var stderr stderrBuffer
	cmd.Stderr = &stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return &PromptResponse{Success: false, Error: fmt.Sprintf("stdin pipe: %v", err)}, nil
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return &PromptResponse{Success: false, Error: fmt.Sprintf("stdout pipe: %v", err)}, nil
	}

	if err := cmd.Start(); err != nil {
		return &PromptResponse{Success: false, Error: utilityStartError(cfg, err)}, nil
	}
	taskmemory.PreferOOMKill(cmd.Process.Pid)
	lifecycle, err := installACPCommandLifecycle(cmd)
	if err != nil {
		e.logger.Warn("failed to install ACP command lifecycle; falling back to process-tree cleanup",
			zap.Error(err))
	}

	defer cleanupACPCommand(ctx, cmd, lifecycle, e.logger)

	// Execute ACP protocol
	mcpServers, dropped := toACPMcpServers(req.MCPServers)
	for _, name := range dropped {
		e.logger.Warn("ACP inference: dropping unsupported MCP server transport",
			zap.String("name", name))
	}
	response, err := e.executeACPSession(ctx, stdin, stdout, workDir, req.AgentID, req.Prompt, model, modelConfigOptions, req.Mode, req.AutoApprovePermissions, mcpServers, cfg.ProviderGatewayAuth, authSessionArgs{policy: cfg.AuthPolicy, consent: stderr.consent()})
	if err != nil {
		failure := withUpstreamHint(err, cfg.ProviderGatewayAuth, stderr.tail())
		if !cfg.LaunchWrapper.IsZero() {
			failure = "wrapped utility execution failed"
			e.logger.Error(failure, zap.String("agent_id", req.AgentID))
		} else {
			e.logger.Error("ACP inference failed", zap.String("agent_id", req.AgentID),
				zap.Error(err), zap.String("stderr", stderr.tail()))
		}
		return &PromptResponse{
			Success:    false,
			Error:      failure,
			DurationMs: int(time.Since(startTime).Milliseconds()),
		}, nil
	}

	return &PromptResponse{
		Success:    true,
		Response:   response,
		Model:      model,
		DurationMs: int(time.Since(startTime).Milliseconds()),
	}, nil
}

// executeACPSession performs the ACP handshake, creates a session, optionally
// sets the session model and mode, sends the prompt, and collects the response
// text. mcpServers, when non-empty, are forwarded to session/new so the agent
// can call MCP tools mid-prompt; an empty slice preserves the legacy "pure
// inference" behaviour.
func (e *ACPInferenceExecutor) executeACPSession(
	ctx context.Context,
	stdin io.Writer,
	stdout io.Reader,
	workDir string,
	agentID string,
	prompt string,
	model string,
	modelConfigOptions map[string]string,
	mode string,
	autoApprovePermissions *bool,
	mcpServers []acp.McpServer,
	gatewayAuth *acpprovider.GatewayAuth,
	authArgs ...authSessionArgs,
) (string, error) {
	authPolicy, consent, _ := authSessionOptions(authArgs)
	updates := newACPProbeNotificationState(agentID)
	// Collect response text from updates
	var responseText strings.Builder
	var mu sync.Mutex

	updateHandler := func(n acp.SessionNotification, _ int) {
		updates.handle(n)
		if n.Update.AgentMessageChunk != nil && n.Update.AgentMessageChunk.Content.Text != nil {
			chunk := sanitizeInferenceChunk(n.Update.AgentMessageChunk.Content.Text.Text)
			if chunk == "" {
				return
			}
			mu.Lock()
			responseText.WriteString(chunk)
			mu.Unlock()
		}
	}

	// Create ACP client
	clientOptions := []acpclient.ClientOption{
		acpclient.WithLogger(e.logger),
		acpclient.WithWorkspaceRoot(workDir),
		acpclient.WithUpdateHandler(updateHandler),
	}
	if autoApprovePermissions != nil && !*autoApprovePermissions {
		clientOptions = append(clientOptions, acpclient.WithPermissionHandler(func(context.Context, *agentctltypes.PermissionRequest) (*agentctltypes.PermissionResponse, error) {
			return &agentctltypes.PermissionResponse{Cancelled: true}, nil
		}))
	}
	client := acpclient.NewClient(clientOptions...)

	// Create ACP connection
	conn := acpclient.NewClientSideConnectionWithLogger(
		client,
		stdin,
		stdout,
		slog.Default().With("component", "acp-inference"),
		acp.WithMaxQueuedNotificationBytes(deliverylimits.ACPNotificationQueueBytes),
	)

	// Initialize ACP handshake
	// Same client capabilities the session adapter and the probe send. This
	// path applies a caller-supplied model below, and an agent that picks its
	// model-picker mode from the handshake advertises a different id set per
	// mode — so opting out here would reject the very model ids the rest of
	// the product hands out.
	initResp, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion:    acp.ProtocolVersionNumber,
		ClientCapabilities: clientCapabilitiesForInference(agentID, gatewayAuth),
		ClientInfo:         inferenceClientInfo(agentID, "kandev-inference", authPolicy),
	})
	if err != nil {
		return "", describeACPFailure(ctx, "initialize", err)
	}
	if err := applyInferenceGatewayAuth(ctx, conn, gatewayAuth); err != nil {
		return "", err
	}
	if err := applyAntigravityAuth(ctx, conn, agentID, authPolicy, initResp, consent); err != nil {
		return "", err
	}

	// Create new session. ACP requires McpServers to be a non-nil slice;
	// callers without tools pass nil and we substitute an empty array here.
	if mcpServers == nil {
		mcpServers = []acp.McpServer{}
	}
	sessionResp, err := conn.NewSession(ctx, acp.NewSessionRequest{
		Cwd:        workDir,
		McpServers: mcpServers,
	})
	if err != nil {
		return "", describeACPFailure(ctx, "session/new", err)
	}

	method := acpcompat.ZCodeCredentialCheckMethod(agentID, initResp.AuthMethods)
	if err := acpclient.CheckZCodeCredentials(ctx, conn, method, sessionResp.ConfigOptions); err != nil {
		return "", err
	}
	sessionID := sessionResp.SessionId
	updates.setSessionID(sessionID)

	// Optionally set the session model before prompting. ACP-first agents
	// declare no CLI ModelFlag, so `--model` is not appended at spawn time.
	// Model selection may be a model-shaped config option (Codex/Cursor) or
	// the older unstable session/set_model method, depending on the agent.
	if model != "" {
		updated, err := applyUtilityModel(ctx, conn, sessionID, model, sessionResp.ConfigOptions, updates)
		if err != nil {
			return "", fmt.Errorf("ACP model selection failed: %w", err)
		}
		if updated != nil {
			sessionResp.ConfigOptions = updated
		}
	}
	if err := validateRequestedConfigOptions(modelConfigOptions, sessionResp.ConfigOptions); err != nil {
		return "", fmt.Errorf("ACP model config selection failed: %w", err)
	}
	if updated, err := applyProbeConfigOptions(
		ctx, conn, sessionID, modelConfigOptions, sessionResp.ConfigOptions, updates,
	); err != nil {
		return "", fmt.Errorf("ACP model config selection failed: %w", err)
	} else if updated != nil {
		sessionResp.ConfigOptions = updated
	}

	// Optionally set the session mode before prompting.
	if mode != "" {
		updated, err := applySessionMode(
			ctx,
			conn,
			sessionID,
			mode,
			sessionResp.ConfigOptions,
			sessionResp.Modes,
			updates,
			true,
		)
		if err != nil {
			return "", err
		}
		if updated != nil {
			sessionResp.ConfigOptions = updated
		}
	}

	// Send prompt and wait for completion
	_, err = conn.Prompt(ctx, acp.PromptRequest{
		SessionId: sessionID,
		Prompt:    []acp.ContentBlock{acp.TextBlock(prompt)},
	})
	if err != nil {
		return "", fmt.Errorf("ACP prompt failed: %w", err)
	}

	mu.Lock()
	result := strings.TrimSpace(responseText.String())
	mu.Unlock()

	return result, nil
}

func applySessionModel(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID acp.SessionId,
	model string,
	configOptions []acp.SessionConfigOption,
) (sessionmodel.Method, error) {
	method, _, err := applySessionModelWithConfigOptions(
		ctx, conn, sessionID, model, configOptions,
	)
	return method, err
}

func applySessionModelWithConfigOptions(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID acp.SessionId,
	model string,
	configOptions []acp.SessionConfigOption,
) (sessionmodel.Method, []acp.SessionConfigOption, error) {
	return sessionmodel.ApplySDKWithConfigOptions(ctx, conn, sessionmodel.Request{
		SessionID:     string(sessionID),
		ModelID:       model,
		ConfigOptions: sessionmodel.FromACP(configOptions),
	})
}

func applySessionConfigOptions(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID string,
	options map[string]string,
) ([]acp.SessionConfigOption, error) {
	configOptions, _, err := applySessionConfigOptionsWithBoundary(
		ctx, conn, sessionID, options, nil,
	)
	return configOptions, err
}

// applySessionConfigOptionsWithBoundary applies a batch of option mutations
// and returns the notification version captured immediately before the final
// mutation. A snapshot from an earlier mutation is not authoritative for the
// batch, so probe callers use that boundary when they wait for a notification.
func applySessionConfigOptionsWithBoundary(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID string,
	options map[string]string,
	state *acpProbeNotificationState,
) ([]acp.SessionConfigOption, int, error) {
	if len(options) == 0 {
		return nil, 0, nil
	}
	keys := make([]string, 0, len(options))
	for key := range options {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var configOptions []acp.SessionConfigOption
	for _, key := range keys {
		previousVersion := 0
		if state != nil {
			previousVersion = state.currentConfigUpdateVersion()
		}
		response, err := conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{
			ValueId: &acp.SetSessionConfigOptionValueId{
				SessionId: acp.SessionId(sessionID),
				ConfigId:  acp.SessionConfigId(key),
				Value:     acp.SessionConfigValueId(options[key]),
			},
		})
		if err != nil {
			return nil, 0, fmt.Errorf("set %q: %w", key, err)
		}
		configOptions = response.ConfigOptions
		if key == keys[len(keys)-1] {
			return configOptions, previousVersion, nil
		}
	}
	return configOptions, 0, nil
}

func filterRequestedConfigOptions(
	requested map[string]string,
	available []acp.SessionConfigOption,
) map[string]string {
	if len(requested) == 0 || len(available) == 0 {
		return nil
	}
	availableValues := make(map[string]map[string]struct{}, len(available))
	for _, option := range available {
		if option.Select == nil {
			continue
		}
		values := make(map[string]struct{})
		for _, choice := range selectOptionsUngrouped(option.Select.Options) {
			values[string(choice.Value)] = struct{}{}
		}
		availableValues[string(option.Select.Id)] = values
	}
	filtered := make(map[string]string, len(requested))
	for id, value := range requested {
		values, ok := availableValues[id]
		if !ok {
			continue
		}
		// Some providers expose a select option without enumerating choices.
		// Keep the persisted value in that case. When choices are present,
		// discard values from a previous model that the new model does not
		// support.
		if len(values) == 0 {
			filtered[id] = value
			continue
		}
		if _, ok := values[value]; ok {
			filtered[id] = value
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return filtered
}

func validateRequestedConfigOptions(
	requested map[string]string,
	available []acp.SessionConfigOption,
) error {
	availableValues := make(map[string]map[string]struct{}, len(available))
	for _, option := range available {
		if option.Select == nil {
			continue
		}
		values := make(map[string]struct{})
		for _, choice := range selectOptionsUngrouped(option.Select.Options) {
			values[string(choice.Value)] = struct{}{}
		}
		availableValues[string(option.Select.Id)] = values
	}
	for id, value := range requested {
		values, ok := availableValues[id]
		if !ok {
			return fmt.Errorf("requested model setting %q is not advertised", id)
		}
		if len(values) == 0 {
			continue
		}
		if _, ok := values[value]; !ok {
			return fmt.Errorf("requested model setting %q value %q is not advertised", id, value)
		}
	}
	return nil
}

// toACPMcpServers converts the cross-process DTO list into the ACP SDK shape.
// Returns nil when there are no entries so callers can use the nil-as-empty
// convention. The second return value carries the names of any DTOs we
// couldn't convert (unsupported transport, e.g. stdio) so the caller can
// surface them in logs rather than having them silently disappear from the
// agent's tool surface.
func toACPMcpServers(in []MCPServerDTO) ([]acp.McpServer, []string) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make([]acp.McpServer, 0, len(in))
	var dropped []string
	for _, s := range in {
		switch strings.ToLower(s.Type) {
		case "http":
			out = append(out, acp.McpServer{Http: &acp.McpServerHttpInline{
				Name:    s.Name,
				Type:    "http",
				Url:     s.URL,
				Headers: toACPHeaders(s.HeaderKVs),
			}})
		case "sse":
			out = append(out, acp.McpServer{Sse: &acp.McpServerSseInline{
				Name:    s.Name,
				Type:    "sse",
				Url:     s.URL,
				Headers: toACPHeaders(s.HeaderKVs),
			}})
		default:
			// Unsupported transport (stdio, or anything else). We don't fail
			// the whole inference call on a single bad entry — the agent can
			// still run with the entries that did convert — but we surface
			// the name so misconfiguration is visible in logs rather than
			// silently leaving the agent without tools it expected to have.
			dropped = append(dropped, s.Name)
		}
	}
	return out, dropped
}

func toACPHeaders(in []HTTPHeaderDTO) []acp.HttpHeader {
	if len(in) == 0 {
		return []acp.HttpHeader{}
	}
	out := make([]acp.HttpHeader, 0, len(in))
	for _, h := range in {
		out = append(out, acp.HttpHeader{Name: h.Name, Value: h.Value})
	}
	return out
}

// Probe runs an ephemeral ACP handshake (initialize + session/new) to discover
// agent capabilities, auth methods, models, and modes. It does not send a prompt.
func (e *ACPInferenceExecutor) Probe(ctx context.Context, req *ProbeRequest) (*ProbeResponse, error) {
	if req.InferenceConfig == nil {
		return &ProbeResponse{Success: false, Error: "inference config is required"}, nil
	}
	cfg := req.InferenceConfig
	if len(cfg.Command) == 0 {
		return &ProbeResponse{Success: false, Error: "inference command is empty"}, nil
	}
	workDir := cfg.WorkDir
	if workDir == "" {
		return &ProbeResponse{Success: false, Error: "work_dir is required for ACP probe"}, nil
	}
	resolvedCmd, cmdErr := resolveSpawnCommandContext(ctx, req.AgentID, cfg)
	if cmdErr != "" {
		return &ProbeResponse{Success: false, Error: cmdErr}, nil
	}

	startTime := time.Now()
	isOpenCode := isOpenCodeACPCommand(cfg.Command)
	var refreshedOpenCodeModels []ProbeModel
	if isOpenCode && req.Refresh {
		refreshedOpenCodeModels = e.loadOpenCodeModels(ctx, resolvedCmd, workDir, true, req.ProfileContext || !cfg.LaunchWrapper.IsZero(), cfg)
	}

	// Probes intentionally omit the model flag so session/new returns the agent's
	// default model and the complete availableModels list.
	args := buildACPCommand(cfg, "")
	var prepared *managedruntime.PreparedRuntime
	// A remembered failure owns the replacement decision. Selecting a repair
	// before prepareProbeRepair would rewrite the prefix/cache and then force a
	// second rewrite when another caller publishes in between.
	if req.Preparation == nil {
		if selected, _ := e.preparation.selectProbeRuntime(ctx, req, cfg); selected != nil {
			rewritten, rewriteErr := selected.RewriteNpxCommand(args)
			if rewriteErr != nil {
				_ = selected.Close()
				return &ProbeResponse{Success: false, Error: "selected managed runtime repair is unusable"}, nil
			}
			prepared, args = selected, rewritten
		}
	}
	var cleanup func()
	defer func() {
		if cleanup != nil {
			cleanup()
		}
		if prepared != nil {
			if closeErr := prepared.Close(); closeErr != nil {
				e.preparation.retainOwner(prepared)
			}
		}
	}()
	env := sanitizeACPEnvForAgent(req.AgentID, cfg)
	env, envErr := prepareAntigravityUtilityEnv(ctx, req.AgentID, cfg, env)
	if envErr != nil {
		return &ProbeResponse{Success: false, Error: envErr.Error(), FailureCode: ProbeFailureUnsupportedContext}, nil
	}
	if req.Preparation != nil {
		packageSpec, ok := managedRuntimeProbePackageForAgent(req.AgentID, cfg.Command)
		if !ok || !e.preparation.validatesDirective(req.Preparation, req.AgentID, string(cfg.Protocol), cfg) {
			return &ProbeResponse{Success: false, Error: "verified managed runtime evidence is stale"}, nil
		}
		if packageSpec != req.Preparation.PackageSpec {
			return &ProbeResponse{Success: false, Error: "verified managed runtime package changed"}, nil
		}
		if prepared != nil {
			_ = prepared.Close()
			prepared = nil
		}
		var prepareErr error
		prepared, prepareErr = e.preparation.prepareProbeRepair(ctx, req, cfg, env, e.logger)
		if prepareErr != nil {
			if prepared != nil {
				e.preparation.retainOwner(prepared)
			}
			return &ProbeResponse{Success: false, Error: "private managed runtime preparation failed"}, nil
		}
		args, prepareErr = prepared.RewriteNpxCommand(args)
		if prepareErr != nil {
			return &ProbeResponse{Success: false, Error: "private managed runtime command validation failed"}, nil
		}
	}
	args, prepareErr := prepareACPLaunch(cfg, req.AgentID, resolvedCmd, args, env)
	if prepareErr != nil {
		return &ProbeResponse{Success: false, Error: prepareErr.Error(), FailureCode: ProbeFailureUnsupportedContext}, nil
	}
	command, commandArgs := args[0], args[1:]

	e.logger.Info("starting ACP probe",
		zap.String("agent_id", req.AgentID),
		zap.Bool("profile_context", req.ProfileContext))

	// Use resolvedCmd (not args[0]) so the allow-list literal is what reaches
	// exec.Command for every built-in agent, and the one exception is the
	// operator-defined command resolveSpawnCommand documents.
	//nolint:gosec // resolvedCmd is an allow-list literal or an operator-registered command
	cmd := exec.CommandContext(ctx, command, commandArgs...)
	cmd.Dir = workDir
	cmd.Env = env
	applyCopilotProbeToken(cmd, req.CopilotAppToken)
	configureACPCommand(cmd, e.logger)

	// Keep the child's stderr. A probe that dies before answering otherwise
	// reports only "peer disconnected before response", and the reason the
	// process gave — an npx resolution failure, a missing runtime, a panic —
	// goes to the void, leaving the UI's "check agent logs" pointing at logs
	// that never carried it.
	var stderr stderrBuffer
	cmd.Stderr = &stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return &ProbeResponse{Success: false, Error: fmt.Sprintf("stdin pipe: %v", err)}, nil
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return &ProbeResponse{Success: false, Error: fmt.Sprintf("stdout pipe: %v", err)}, nil
	}
	if err := cmd.Start(); err != nil {
		return &ProbeResponse{Success: false, Error: utilityStartError(cfg, err)}, nil
	}
	taskmemory.PreferOOMKill(cmd.Process.Pid)
	lifecycle, err := installACPCommandLifecycle(cmd)
	if err != nil {
		e.logger.Warn("failed to install ACP command lifecycle; falling back to process-tree cleanup",
			zap.Error(err))
	}
	var cleanupOnce sync.Once
	cleanup = func() {
		cleanupOnce.Do(func() { cleanupACPCommand(ctx, cmd, lifecycle, e.logger) })
	}

	publishInitialized := func() {
		if prepared == nil || prepared.RepairPublished() {
			return
		}
		if publishErr := e.preparation.publishProbeRepair(ctx, prepared, req, cfg); publishErr != nil {
			e.logger.Warn("managed runtime ACP probe repair publication failed", zap.Error(publishErr))
		}
	}
	resp, err := e.probeACPSessionWithContext(
		ctx, stdin, stdout, workDir, req.AgentID, req.Model, req.Mode, req.ConfigOptions, cfg.ProviderGatewayAuth,
		authSessionArgs{policy: cfg.AuthPolicy, consent: stderr.consent(), onInitialized: publishInitialized},
	)
	if err != nil {
		var authErr *probeAuthRequiredError
		if errors.As(err, &authErr) && authErr.response != nil {
			cleanup()
			authErr.response.DurationMs = int(time.Since(startTime).Milliseconds())
			return authErr.response, nil
		}
		cleanup()
		stderrTail, logTail := stderr.probeTails()
		// Classification uses raw evidence; only the complete-line projection
		// reaches the sanitized diagnostic log.
		managedFailureCode := managedRuntimeProbeFailureCode(cfg.Command, stderrTail)
		cacheEvidence := e.preparation.managedRuntimeCacheEvidenceForProbe(
			ctx, req.AgentID, string(cfg.Protocol), cfg, args, cmd.Env, cmd.Path, cmd.Dir, &stderr, e.logger,
		)
		failureCode := managedFailureCode
		failureMessage := sanitizeProbeDiagnostic(withUpstreamHint(err, cfg.ProviderGatewayAuth, stderrTail))
		if req.ProfileContext || !cfg.LaunchWrapper.IsZero() {
			failureMessage, failureCode = sanitizeProfileProbeFailure(err, stderrTail)
		}
		if cacheEvidence != nil {
			failureCode = ProbeFailureManagedRuntimeCacheIncomplete
			managedFailureCode = ProbeFailureManagedRuntimeCacheIncomplete
		}
		e.logProbeFailure(req, err, logTail, failureCode, managedFailureCode)
		return &ProbeResponse{
			Success:       false,
			Error:         failureMessage,
			FailureCode:   failureCode,
			CacheEvidence: cacheEvidence,
			DurationMs:    int(time.Since(startTime).Milliseconds()),
		}, nil
	}
	if len(resp.Models) == 0 && isOpenCode {
		if len(refreshedOpenCodeModels) == 0 {
			refreshedOpenCodeModels = e.loadOpenCodeModels(ctx, resolvedCmd, workDir, false, req.ProfileContext || !cfg.LaunchWrapper.IsZero(), cfg)
		}
		resp.Models = refreshedOpenCodeModels
	}
	observationPrefix := cfg.CommandPrefix
	if !cfg.LaunchWrapper.IsZero() {
		observationPrefix = cfg.LaunchWrapper.Argv
	}
	resp.RuntimeInfo = e.collectRuntimeObservation(
		ctx,
		req.RuntimeObservation,
		cfg.Command,
		observationPrefix,
		args,
		cmd.Env,
		cmd.Path,
		cmd.Dir,
		resp.AgentVersion,
	)
	if req.Preparation != nil {
		e.preparation.retireProbeAttempt(req.Preparation.ProbeAttemptID)
	}

	resp.Success = true
	resp.DurationMs = int(time.Since(startTime).Milliseconds())
	return resp, nil
}

func managedRuntimeProbeFailureCode(command []string, stderr string) ProbeFailureCode {
	packageSpec, ok := managedRuntimeProbePackageSpec(command)
	if !ok {
		return ""
	}
	if npmresolution.MatchesRawReleaseAgePolicy(stderr, packageSpec) {
		return ProbeFailureManagedRuntimeNPMPolicy
	}
	if !npmresolution.MatchesExactPackage(stderr, packageSpec) {
		return ""
	}
	return ProbeFailureManagedRuntimeNPMResolution
}

func managedRuntimeProbePackageSpec(command []string) (string, bool) {
	if len(command) < 6 || command[2] != codexNpmPreferOfflineFlag {
		return "", false
	}
	packageName, ok := managedruntime.PackageNameFromExactSpec(command[5])
	if !ok {
		return "", false
	}
	invocation, err := managedruntime.ParseManagedNPMInvocation(command, packageName, nil)
	if err != nil {
		return "", false
	}
	return invocation.PackageSpec, true
}

// isOpenCodeACPCommand reports whether the configured ACP probe command is
// OpenCode's ACP transport.
func isOpenCodeACPCommand(command []string) bool {
	return len(command) >= 2 &&
		filepath.Base(command[0]) == openCodeCommand &&
		command[1] == openCodeACPSubcommand
}

// loadOpenCodeModels runs OpenCode's CLI model listing and logs failures
// without failing the broader ACP capability probe.
func (e *ACPInferenceExecutor) loadOpenCodeModels(
	ctx context.Context,
	resolvedCmd string,
	workDir string,
	refresh bool,
	profileContext bool,
	configs ...*InferenceConfigDTO,
) []ProbeModel {
	models, err := probeOpenCodeModels(ctx, resolvedCmd, workDir, refresh, configs...)
	if err != nil {
		message := "ACP probe: failed to list opencode models"
		if profileContext {
			message = "ACP profile probe: secondary model discovery failed"
		}
		safeError := sanitizeProbeDiagnostic(err.Error())
		e.logger.Warn(message+": "+safeError,
			zap.String("agent_id", "opencode-acp"), zap.String("error", safeError))
		return nil
	}
	if len(models) == 0 {
		e.logger.Warn("ACP probe: opencode models returned no valid model entries",
			zap.String("agent_id", "opencode-acp"))
	}
	return models
}

// probeOpenCodeModels lists OpenCode's models, optionally refreshing its cache.
func probeOpenCodeModels(
	ctx context.Context,
	resolvedCmd string,
	workDir string,
	refresh bool,
	configs ...*InferenceConfigDTO,
) ([]ProbeModel, error) {
	args := []string{"models"}
	if refresh {
		args = append(args, "--refresh")
	}
	cfg := &InferenceConfigDTO{WorkDir: workDir}
	if len(configs) > 0 && configs[0] != nil {
		cfg = configs[0]
	}
	env := sanitizeEnvForAgent(cfg)
	argv, err := prepareACPLaunch(cfg, "", resolvedCmd, append([]string{resolvedCmd}, args...), env)
	if err != nil {
		return nil, err
	}
	//nolint:gosec // prepareACPLaunch admits the child and validates the authorized wrapper.
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = workDir
	cmd.Env = environWithNoColor(env)
	out, err := runACPCommandWithOutput(ctx, cmd, zap.NewNop())
	if err != nil {
		return nil, err
	}
	return parseOpenCodeModelsOutput(string(out)), nil
}

// environWithNoColor returns an environment that forces NO_COLOR=1, replacing
// any caller-provided value.
func environWithNoColor(environ []string) []string {
	env := make([]string, 0, len(environ)+1)
	for _, item := range environ {
		if !strings.HasPrefix(item, "NO_COLOR=") {
			env = append(env, item)
		}
	}
	return append(env, "NO_COLOR=1")
}

// commandErrorWithStderr preserves stderr from failed commands when Go exposes
// it through exec.ExitError.
func commandErrorWithStderr(err error, capturedStderr string) error {
	if stderr := strings.TrimSpace(capturedStderr); stderr != "" {
		return fmt.Errorf("%w: %s", err, stderr)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		stderr := strings.TrimSpace(string(exitErr.Stderr))
		if stderr != "" {
			return fmt.Errorf("%w: %s", err, stderr)
		}
	}
	return err
}

// parseOpenCodeModelsOutput converts newline-delimited OpenCode model IDs into
// deduplicated probe model entries.
func parseOpenCodeModelsOutput(output string) []ProbeModel {
	seen := make(map[string]struct{})
	var models []ProbeModel
	for _, line := range strings.Split(output, "\n") {
		id := strings.TrimSpace(line)
		if !isOpenCodeModelID(id) {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		models = append(models, ProbeModel{ID: id, Name: id})
	}
	return models
}

// isOpenCodeModelID accepts model-like OpenCode IDs and rejects decoration or
// progress lines from CLI output.
func isOpenCodeModelID(id string) bool {
	return strings.Contains(id, "/") && !strings.ContainsAny(id, " \t\r")
}

type acpProbeNotificationState struct {
	agentID             string
	mu                  sync.Mutex
	sessionID           acp.SessionId
	commands            []ProbeCommand
	configOptions       []acp.SessionConfigOption
	configUpdateVersion int
	gotCommands         chan struct{}
	gotConfigOptions    chan struct{}
}

func newACPProbeNotificationState(agentID string) *acpProbeNotificationState {
	return &acpProbeNotificationState{
		agentID:          agentID,
		gotCommands:      make(chan struct{}, 1),
		gotConfigOptions: make(chan struct{}, 1),
	}
}

func (s *acpProbeNotificationState) setSessionID(sessionID acp.SessionId) {
	s.mu.Lock()
	s.sessionID = sessionID
	s.mu.Unlock()
}

func (s *acpProbeNotificationState) handle(n acp.SessionNotification) {
	if update := n.Update.ConfigOptionUpdate; update != nil {
		s.mu.Lock()
		activeSession := s.sessionID != "" && n.SessionId == s.sessionID
		if activeSession {
			s.configOptions = copySessionConfigOptions(update.ConfigOptions)
			s.configUpdateVersion++
		}
		s.mu.Unlock()
		if activeSession {
			select {
			case s.gotConfigOptions <- struct{}{}:
			default:
			}
		}
	}
	if update := n.Update.AvailableCommandsUpdate; update != nil {
		s.mu.Lock()
		s.commands = s.commands[:0]
		for _, command := range update.AvailableCommands {
			s.commands = append(s.commands, ProbeCommand{
				Name:        command.Name,
				Description: acpcompat.NormalizeCommandDescription(s.agentID, command.Description),
			})
		}
		s.mu.Unlock()
		select {
		case s.gotCommands <- struct{}{}:
		default:
		}
	}
}

func copySessionConfigOptions(options []acp.SessionConfigOption) []acp.SessionConfigOption {
	copyOfOptions := make([]acp.SessionConfigOption, len(options))
	copy(copyOfOptions, options)
	return copyOfOptions
}

func (s *acpProbeNotificationState) currentConfigUpdateVersion() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.configUpdateVersion
}

func (s *acpProbeNotificationState) waitForConfigUpdate(
	ctx context.Context,
	previousVersion int,
) ([]acp.SessionConfigOption, bool, error) {
	timer := time.NewTimer(acpProbeConfigWait)
	defer timer.Stop()
	for {
		select {
		case <-s.gotConfigOptions:
			s.mu.Lock()
			if s.configUpdateVersion > previousVersion {
				updated := copySessionConfigOptions(s.configOptions)
				s.mu.Unlock()
				return updated, true, nil
			}
			s.mu.Unlock()
		case <-timer.C:
			return nil, false, nil
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
}

func (s *acpProbeNotificationState) commandsSnapshot() []ProbeCommand {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ProbeCommand(nil), s.commands...)
}

func waitForProbeCommands(ctx context.Context, state *acpProbeNotificationState) {
	select {
	case <-state.gotCommands:
	case <-time.After(1 * time.Second):
	case <-ctx.Done():
	}
}

type acpSessionModeSetter interface {
	SetSessionMode(context.Context, acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error)
}

type acpModeConn interface {
	sessionmodel.SDKConn
	acpSessionModeSetter
}

func applySessionMode(
	ctx context.Context,
	conn acpModeConn,
	sessionID acp.SessionId,
	mode string,
	configOptions []acp.SessionConfigOption,
	legacyModes *acp.SessionModeState,
	state *acpProbeNotificationState,
	requireConfirmation bool,
) ([]acp.SessionConfigOption, error) {
	modeOption := findSelectConfigOption(configOptions, acp.SessionConfigOptionCategoryMode)
	if modeOption == nil {
		return applyLegacySessionMode(ctx, conn, sessionID, mode, state, !requireConfirmation)
	}
	if !modeOptionAdvertisesValue(modeOption, mode) {
		return nil, fmt.Errorf("ACP mode %q is not advertised by config option %q", mode, modeOption.Id)
	}

	previousVersion := state.currentConfigUpdateVersion()
	response, err := conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{
		ValueId: &acp.SetSessionConfigOptionValueId{
			SessionId: sessionID,
			ConfigId:  modeOption.Id,
			Value:     acp.SessionConfigValueId(mode),
		},
	})
	if err != nil {
		if !sessionmodel.IsMethodNotFound(err) || !legacyModeStateAdvertises(legacyModes, mode) {
			return nil, fmt.Errorf("ACP session/set_config_option mode failed: %w", err)
		}
		return applyLegacySessionMode(ctx, conn, sessionID, mode, state, !requireConfirmation)
	}

	if response.ConfigOptions != nil {
		if effective, present := configModeValue(response.ConfigOptions, modeOption.Id); present {
			if effective != mode {
				return nil, fmt.Errorf("ACP mode %q was not confirmed; provider selected %q", mode, effective)
			}
			return response.ConfigOptions, nil
		}
		if requireConfirmation {
			return nil, fmt.Errorf("ACP mode %q was not confirmed", mode)
		}
		return response.ConfigOptions, nil
	}
	updated, received, err := state.waitForConfigUpdate(ctx, previousVersion)
	if err != nil {
		return nil, err
	}
	if !received {
		if requireConfirmation {
			return nil, fmt.Errorf("ACP mode %q was not confirmed", mode)
		}
		return nil, nil
	}
	effective, present := configModeValue(updated, modeOption.Id)
	if !present || effective != mode {
		return nil, fmt.Errorf("ACP mode %q was not confirmed", mode)
	}
	return updated, nil
}

func applyLegacySessionMode(
	ctx context.Context,
	conn acpSessionModeSetter,
	sessionID acp.SessionId,
	mode string,
	state *acpProbeNotificationState,
	waitForConfigUpdate bool,
) ([]acp.SessionConfigOption, error) {
	previousVersion := state.currentConfigUpdateVersion()
	if _, err := conn.SetSessionMode(ctx, acp.SetSessionModeRequest{
		SessionId: sessionID,
		ModeId:    acp.SessionModeId(mode),
	}); err != nil {
		return nil, fmt.Errorf("ACP session/set_mode failed: %w", err)
	}
	if !waitForConfigUpdate {
		return nil, nil
	}
	updated, received, err := state.waitForConfigUpdate(ctx, previousVersion)
	if err != nil {
		return nil, err
	}
	if !received {
		return nil, nil
	}
	return updated, nil
}

func applyProbeModel(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID acp.SessionId,
	model string,
	configOptions []acp.SessionConfigOption,
	state *acpProbeNotificationState,
) ([]acp.SessionConfigOption, error) {
	return applyModelAndRefreshConfigOptions(ctx, conn, sessionID, model, configOptions, state, true)
}

func applyUtilityModel(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID acp.SessionId,
	model string,
	configOptions []acp.SessionConfigOption,
	state *acpProbeNotificationState,
) ([]acp.SessionConfigOption, error) {
	return applyModelAndRefreshConfigOptions(ctx, conn, sessionID, model, configOptions, state, false)
}

func applyModelAndRefreshConfigOptions(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID acp.SessionId,
	model string,
	configOptions []acp.SessionConfigOption,
	state *acpProbeNotificationState,
	requireModelSupport bool,
) ([]acp.SessionConfigOption, error) {
	previousVersion := state.currentConfigUpdateVersion()
	method, returnedConfigOptions, err := applySessionModelWithConfigOptions(
		ctx, conn, sessionID, model, configOptions,
	)
	if err != nil {
		return nil, fmt.Errorf("ACP model selection failed: %w", err)
	}
	if method == sessionmodel.MethodNone {
		if requireModelSupport {
			return nil, fmt.Errorf("ACP provider does not support model selection")
		}
		return nil, nil
	}
	if returnedConfigOptions != nil {
		return returnedConfigOptions, nil
	}
	updated, received, err := state.waitForConfigUpdate(ctx, previousVersion)
	if err != nil {
		return nil, err
	}
	if !received {
		if method == sessionmodel.MethodSetModel {
			// The legacy session/set_model RPC applied the model, but the agent
			// surfaces no per-model config options and pushes no follow-up
			// config-update notification (e.g. auggie, which advertises a flat
			// model list and answers session/set_model with an empty result).
			// That is a valid empty resolution, not a failure: the caller keeps
			// the session-advertised options.
			return nil, nil
		}
		// A typed session/set_config_option that returns neither inline options
		// nor a config-update notification leaves us without an authoritative
		// snapshot for the newly selected model. Keeping the pre-switch
		// session/new snapshot would report the previous model's options as the
		// current configuration, so treat this as a failure.
		return nil, fmt.Errorf("ACP model selection returned no configuration options")
	}
	return updated, nil
}

func applyProbeConfigOptions(
	ctx context.Context,
	conn sessionmodel.SDKConn,
	sessionID acp.SessionId,
	requested map[string]string,
	available []acp.SessionConfigOption,
	state *acpProbeNotificationState,
) ([]acp.SessionConfigOption, error) {
	requested = filterRequestedConfigOptions(requested, available)
	if len(requested) == 0 {
		return nil, nil
	}
	returnedConfigOptions, previousVersion, err := applySessionConfigOptionsWithBoundary(
		ctx, conn, string(sessionID), requested, state,
	)
	if err != nil {
		return nil, fmt.Errorf("ACP model config selection failed: %w", err)
	}
	if returnedConfigOptions != nil {
		return returnedConfigOptions, nil
	}
	updated, received, err := state.waitForConfigUpdate(ctx, previousVersion)
	if err != nil {
		return nil, err
	}
	if !received {
		return nil, fmt.Errorf("ACP model config selection returned no configuration options")
	}
	return updated, nil
}

// probeACPSessionWithContext performs a model-aware probe with optional mode
// and configuration selections. The returned options are always the latest
// complete snapshot observed from the provider.
func (e *ACPInferenceExecutor) probeACPSessionWithContext(
	ctx context.Context,
	stdin io.Writer,
	stdout io.Reader,
	workDir string,
	agentID string,
	model string,
	mode string,
	requestedConfigOptions map[string]string,
	gatewayAuth *acpprovider.GatewayAuth,
	authArgs ...authSessionArgs,
) (*ProbeResponse, error) {
	authPolicy, consent, onInitialized := authSessionOptions(authArgs)
	updates := newACPProbeNotificationState(agentID)

	client := acpclient.NewClient(
		acpclient.WithLogger(e.logger),
		acpclient.WithWorkspaceRoot(workDir),
		acpclient.WithUpdateHandler(func(n acp.SessionNotification, _ int) {
			updates.handle(n)
		}),
	)

	conn := acpclient.NewClientSideConnectionWithLogger(
		client,
		stdin,
		stdout,
		slog.Default().With("component", "acp-probe"),
		acp.WithMaxQueuedNotificationBytes(deliverylimits.ACPNotificationQueueBytes),
	)

	// Advertise the same model-picker capability the live session adapter sends.
	// cursor-agent picks its model picker mode from this handshake, so a probe
	// that opts out reports the exploded fast=true model rows while sessions run
	// on the bare ids — the agent-models surface would then offer a model list no
	// session uses, and a model id the UI cannot select. The probe intentionally
	// omits the live adapter's terminal_output base capability.
	initResp, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion:    acp.ProtocolVersionNumber,
		ClientCapabilities: clientCapabilitiesForInference(agentID, gatewayAuth),
		ClientInfo:         inferenceClientInfo(agentID, "kandev-probe", authPolicy),
	})
	if err != nil {
		return nil, describeACPFailure(ctx, "initialize", err)
	}
	if onInitialized != nil {
		onInitialized()
	}
	if err := applyInferenceGatewayAuth(ctx, conn, gatewayAuth); err != nil {
		return nil, err
	}
	if err := applyAntigravityAuth(ctx, conn, agentID, authPolicy, initResp, consent); err != nil {
		return probeAuthFailure(agentID, initResp, err)
	}

	zcodeMethod := acpcompat.ZCodeCredentialCheckMethod(agentID, initResp.AuthMethods)
	configOnly := model == "" && mode == "" && len(requestedConfigOptions) == 0 && zcodeMethod == ""
	if configOnly && initResp.AgentCapabilities.SessionCapabilities.Options != nil {
		out, err := e.probeSessionOptions(ctx, conn, workDir, agentID, initResp)
		if err != nil {
			if errors.Is(err, acp.ErrPeerDisconnected) || ctx.Err() != nil {
				return nil, describeACPFailure(ctx, "session/options", err)
			}
			return probeAuthFailure(agentID, initResp, err)
		}
		if out != nil {
			return out, nil
		}
	}

	sessionResp, err := conn.NewSession(ctx, acp.NewSessionRequest{
		Cwd:        workDir,
		McpServers: []acp.McpServer{},
	})
	if err != nil {
		return nil, describeACPFailure(ctx, "session/new", err)
	}
	method := zcodeMethod
	if err := acpclient.CheckZCodeCredentials(ctx, conn, method, sessionResp.ConfigOptions); err != nil {
		return probeAuthFailure(agentID, initResp, err)
	}
	updates.setSessionID(sessionResp.SessionId)

	// Mode can change the provider's available options. Apply it before the
	// model and use the resulting notification, when present, as the next
	// model-selection snapshot.
	//
	// A mode the agent did not advertise is left unapplied: repository-local
	// modes (for example OpenCode agents defined in a checkout's opencode.json)
	// only exist once a task session opens in that checkout. The probe runs in
	// a scratch workspace, so rejecting the probe would block saving profiles
	// and workflow rules for a mode the real session applies fine. Task
	// sessions still apply the mode and fail loudly when it is invalid.
	if mode != "" && sessionAllowsMode(sessionResp, mode) {
		updated, err := applySessionMode(
			ctx, conn, sessionResp.SessionId, mode, sessionResp.ConfigOptions, sessionResp.Modes, updates, false,
		)
		if err != nil {
			return nil, err
		}
		if updated != nil {
			sessionResp.ConfigOptions = updated
		}
	}

	if model != "" {
		updated, err := applyProbeModel(
			ctx, conn, sessionResp.SessionId, model, sessionResp.ConfigOptions, updates,
		)
		if err != nil {
			return nil, err
		}
		if updated != nil {
			sessionResp.ConfigOptions = updated
		}
		// A legacy session/set_model reply does not restate the current model.
		if sessionResp.LegacyModels != nil {
			sessionResp.LegacyModels.CurrentModelId = model
		}
	}
	if updated, err := applyProbeConfigOptions(
		ctx,
		conn,
		sessionResp.SessionId,
		requestedConfigOptions,
		sessionResp.ConfigOptions,
		updates,
	); err != nil {
		return nil, err
	} else if updated != nil {
		sessionResp.ConfigOptions = updated
	}

	// Agents that don't advertise commands (or push them later) simply yield
	// an empty Commands slice.
	waitForProbeCommands(ctx, updates)

	out := buildInitProbeFields(agentID, initResp)
	applySessionProbeFields(out, sessionResp, agentID)
	out.Commands = updates.commandsSnapshot()
	return out, nil
}

// sessionOptionsTimeout bounds the optional session/options request.
const sessionOptionsTimeout = 10 * time.Second

// probeSessionOptions reads settings without opening a session. It returns no
// response and no error when session/new must answer instead: the call is
// unsupported or slow, or the options do not cover both models and modes, which
// an agent may advertise only through session/new. Authentication and transport
// failures are returned.
func (e *ACPInferenceExecutor) probeSessionOptions(
	ctx context.Context,
	conn *acp.ClientSideConnection,
	workDir, agentID string,
	initResp acp.InitializeResponse,
) (*ProbeResponse, error) {
	optionsCtx, cancel := context.WithTimeout(ctx, sessionOptionsBudget(ctx))
	defer cancel()
	resp, err := conn.SessionOptions(optionsCtx, acp.SessionOptionsRequest{Cwd: workDir})
	if err != nil {
		if optionsProbeFailureIsFatal(ctx, err) {
			return nil, err
		}
		e.logger.Debug("session/options probe failed, opening a session instead",
			zap.String("agent_id", agentID), zap.Error(err))
		return nil, nil
	}
	out := buildInitProbeFields(agentID, initResp)
	applySessionProbeFields(out, acp.NewSessionResponse{ConfigOptions: resp.ConfigOptions}, agentID)
	if len(out.Models) == 0 || len(out.Modes) == 0 {
		return nil, nil
	}
	return out, nil
}

// sessionOptionsBudget leaves most of the probe deadline for the session/new
// fallback.
func sessionOptionsBudget(ctx context.Context) time.Duration {
	budget := sessionOptionsTimeout
	if deadline, ok := ctx.Deadline(); ok {
		budget = min(budget, time.Until(deadline)/4)
	}
	return budget
}

func optionsProbeFailureIsFatal(ctx context.Context, err error) bool {
	if ctx.Err() != nil || errors.Is(err, acp.ErrPeerDisconnected) || isAuthRequiredError(err) {
		return true
	}
	var rpc *acp.RequestError
	return errors.As(err, &rpc) && rpc.Code == -32000
}

// buildInitProbeFields populates agent info, protocol version, capabilities and
// auth methods from an ACP initialize response.
func buildInitProbeFields(agentID string, initResp acp.InitializeResponse) *ProbeResponse {
	out := &ProbeResponse{
		ProtocolVersion: int(initResp.ProtocolVersion),
		LoadSession:     initResp.AgentCapabilities.LoadSession,
		PromptCapabilities: ProbePromptCapabilities{
			Image:           initResp.AgentCapabilities.PromptCapabilities.Image,
			Audio:           initResp.AgentCapabilities.PromptCapabilities.Audio,
			EmbeddedContext: initResp.AgentCapabilities.PromptCapabilities.EmbeddedContext,
		},
	}
	if initResp.AgentInfo != nil {
		out.AgentName = initResp.AgentInfo.Name
		out.AgentVersion = initResp.AgentInfo.Version
	}
	out.AgentVersion = acpcompat.ObservedAgentVersion(agentID, out.AgentVersion, initResp.Meta)
	for _, m := range initResp.AuthMethods {
		id, name, desc, meta := acpclient.AuthMethodFields(m)
		if id == "" && name == "" {
			continue
		}
		out.AuthMethods = append(out.AuthMethods, ProbeAuthMethod{
			ID:          id,
			Name:        name,
			Description: derefString(desc),
			Meta:        meta,
		})
	}
	return out
}

// applySessionProbeFields populates models and modes from an ACP session/new response.
//
// As of acp-go-sdk v0.13.5 the legacy unstable `models` field on
// NewSessionResponse was removed upstream; model and mode selection are
// surfaced through the typed `configOptions[]` carrier with
// `category: model | mode`. The kdlbs fork restores read-only parsing of the
// top-level `models` field via acp.LegacyModels for agents that haven't
// migrated yet (auggie 0.29.x). The legacy `modes` field is still present on
// the SDK type and we keep populating from it for older agents.
func applySessionProbeFields(out *ProbeResponse, sessionResp acp.NewSessionResponse, agentID string) {
	out.ConfigOptions = probeConfigOptions(sessionResp.ConfigOptions)
	modeOption := findSelectConfigOption(sessionResp.ConfigOptions, acp.SessionConfigOptionCategoryMode)
	if modeOption != nil {
		applyConfigOptionsAsModes(out, modeOption)
	} else if sessionResp.Modes != nil {
		out.CurrentModeID = string(sessionResp.Modes.CurrentModeId)
		for _, m := range sessionResp.Modes.AvailableModes {
			out.Modes = append(out.Modes, ProbeMode{
				ID:          string(m.Id),
				Name:        m.Name,
				Description: derefString(m.Description),
				Meta:        m.Meta,
			})
		}
	}
	applyConfigOptionsAsModels(out, sessionResp.ConfigOptions)
	if len(out.Models) == 0 {
		applyLegacyModelsFallback(out, sessionResp.LegacyModels)
	}
	applySessionCompatibility(out, agentID)
}

func applySessionCompatibility(out *ProbeResponse, agentID string) {
	models := make([]acpcompat.Model, 0, len(out.Models))
	for _, model := range out.Models {
		models = append(models, acpcompat.Model{ID: model.ID, Name: model.Name, Meta: model.Meta})
	}
	base := make([]streams.ConfigOption, 0, len(out.ConfigOptions))
	for _, option := range out.ConfigOptions {
		converted := streams.ConfigOption{
			Type:         option.Type,
			ID:           option.ID,
			Name:         option.Name,
			Description:  option.Description,
			CurrentValue: option.CurrentValue,
			Category:     option.Category,
			Catalog:      option.Catalog,
			Advertised:   true,
		}
		for _, choice := range option.Options {
			converted.Options = append(converted.Options, streams.ConfigOptionValue{
				Value:       choice.Value,
				Name:        choice.Name,
				Description: choice.Description,
			})
		}
		base = append(base, converted)
	}
	normalized := acpcompat.NormalizeSessionConfig(agentID, base, models, out.CurrentModelID)
	if agentID == acpcompat.PiAgentID && len(base) > 0 {
		out.Modes = nil
		out.CurrentModeID = ""
		if option, ok := acpcompat.ThinkingOption(base); ok {
			out.CurrentModeID = option.CurrentValue
			for _, choice := range option.Options {
				out.Modes = append(out.Modes, ProbeMode{ID: choice.Value, Name: choice.Name, Description: choice.Description})
			}
		}
	}

	out.ConfigOptions = make([]ProbeConfigOption, 0, len(normalized))
	for _, option := range normalized {
		converted := ProbeConfigOption{
			Type:         option.Type,
			ID:           option.ID,
			Name:         option.Name,
			Description:  option.Description,
			CurrentValue: option.CurrentValue,
			Category:     option.Category,
			Catalog:      option.Catalog,
		}
		for _, choice := range option.Options {
			converted.Options = append(converted.Options, ProbeConfigOptionChoice{
				Value:       choice.Value,
				Name:        choice.Name,
				Description: choice.Description,
			})
		}
		out.ConfigOptions = append(out.ConfigOptions, converted)
	}
}

// applyLegacyModelsFallback fills out.Models / out.CurrentModelID from the
// pre-v0.13.5 top-level `models` field still emitted by agents like
// auggie 0.29.x. Only invoked when typed configOptions[category=model] did
// not produce a model list, so the new surface always wins when present.
func applyLegacyModelsFallback(out *ProbeResponse, legacy *acp.LegacyModels) {
	if legacy == nil || len(legacy.AvailableModels) == 0 {
		return
	}
	out.CurrentModelID = legacy.CurrentModelId
	for _, m := range legacy.AvailableModels {
		out.Models = append(out.Models, ProbeModel{
			ID:          m.ModelId,
			Name:        m.Name,
			Description: derefString(m.Description),
			Meta:        m.Meta,
		})
	}
}

func probeConfigOptions(opts []acp.SessionConfigOption) []ProbeConfigOption {
	out := make([]ProbeConfigOption, 0, len(opts))
	for _, opt := range opts {
		sel := opt.Select
		if sel == nil {
			continue
		}
		config := ProbeConfigOption{
			Type:         sel.Type,
			ID:           string(sel.Id),
			Name:         sel.Name,
			Description:  derefString(sel.Description),
			CurrentValue: string(sel.CurrentValue),
			Catalog:      acpcompat.CatalogFromSelectOptions(sel.Options),
		}
		if sel.Category != nil {
			config.Category = string(*sel.Category)
		}
		for _, item := range selectOptionsUngrouped(sel.Options) {
			config.Options = append(config.Options, ProbeConfigOptionChoice{
				Value:       string(item.Value),
				Name:        item.Name,
				Description: derefString(item.Description),
			})
		}
		out = append(out, config)
	}
	return out
}

// applyConfigOptionsAsModels extracts a ProbeModel list from any
// configOptions[] entry tagged with category=model. Used as a fallback when
// the legacy `models` field is omitted by the agent.
func applyConfigOptionsAsModels(out *ProbeResponse, opts []acp.SessionConfigOption) {
	sel := findSelectConfigOption(opts, acp.SessionConfigOptionCategoryModel)
	if sel == nil {
		return
	}
	out.CurrentModelID = string(sel.CurrentValue)
	for _, opt := range selectOptionsUngrouped(sel.Options) {
		out.Models = append(out.Models, ProbeModel{
			ID:          string(opt.Value),
			Name:        opt.Name,
			Description: derefString(opt.Description),
			Meta:        opt.Meta,
		})
	}
}

// applyConfigOptionsAsModes mirrors applyConfigOptionsAsModels for modes.
func applyConfigOptionsAsModes(out *ProbeResponse, sel *acp.SessionConfigOptionSelect) {
	for _, opt := range selectOptionsUngrouped(sel.Options) {
		if string(opt.Value) == string(sel.CurrentValue) {
			out.CurrentModeID = string(sel.CurrentValue)
		}
		out.Modes = append(out.Modes, ProbeMode{
			ID:          string(opt.Value),
			Name:        opt.Name,
			Description: derefString(opt.Description),
			Meta:        opt.Meta,
		})
	}
}

// sessionAllowsMode reports whether a mode can be applied to a fresh session.
// An agent that did not advertise any mode state cannot tell, so every mode is
// attempted there to preserve the previous behavior. An advertised mode list,
// including an authoritative empty one, marks modes outside it as
// repository-local: those are skipped rather than failed; see
// probeACPSessionWithContext.
func sessionAllowsMode(sessionResp acp.NewSessionResponse, mode string) bool {
	advertised, present := sessionAdvertisedModeIDs(sessionResp)
	if !present {
		return true
	}
	_, ok := advertised[mode]
	return ok
}

// sessionAdvertisedModeIDs returns the mode IDs from the preferred carrier.
// A present config select is authoritative, including when it has no choices;
// otherwise the legacy modes state is used.
func sessionAdvertisedModeIDs(sessionResp acp.NewSessionResponse) (map[string]struct{}, bool) {
	if sel := findSelectConfigOption(sessionResp.ConfigOptions, acp.SessionConfigOptionCategoryMode); sel != nil {
		advertised := make(map[string]struct{})
		for _, opt := range selectOptionsUngrouped(sel.Options) {
			advertised[string(opt.Value)] = struct{}{}
		}
		return advertised, true
	}
	if sessionResp.Modes == nil {
		return nil, false
	}
	advertised := make(map[string]struct{}, len(sessionResp.Modes.AvailableModes))
	for _, mode := range sessionResp.Modes.AvailableModes {
		advertised[string(mode.Id)] = struct{}{}
	}
	return advertised, true
}

func legacyModeStateAdvertises(modes *acp.SessionModeState, mode string) bool {
	if modes == nil {
		return false
	}
	for _, candidate := range modes.AvailableModes {
		if string(candidate.Id) == mode {
			return true
		}
	}
	return false
}

func modeOptionAdvertisesValue(option *acp.SessionConfigOptionSelect, mode string) bool {
	for _, candidate := range selectOptionsUngrouped(option.Options) {
		if string(candidate.Value) == mode {
			return true
		}
	}
	return false
}

func configModeValue(options []acp.SessionConfigOption, configID acp.SessionConfigId) (string, bool) {
	for _, option := range options {
		selectOption := option.Select
		if selectOption == nil {
			continue
		}
		if selectOption.Id == configID {
			return string(selectOption.CurrentValue), true
		}
	}
	return "", false
}

// findSelectConfigOption returns the first Select-typed configOption whose
// category matches. Boolean toggles and other categories are skipped.
func findSelectConfigOption(opts []acp.SessionConfigOption, want acp.SessionConfigOptionCategory) *acp.SessionConfigOptionSelect {
	for i := range opts {
		sel := opts[i].Select
		if sel == nil || sel.Category == nil {
			continue
		}
		if *sel.Category == want {
			return sel
		}
	}
	return nil
}

// selectOptionsUngrouped flattens a SessionConfigSelectOptions union to a
// plain slice. Grouped options are flattened group-by-group so callers do not
// need to care about the nesting.
func selectOptionsUngrouped(opts acp.SessionConfigSelectOptions) []acp.SessionConfigSelectOption {
	if opts.Ungrouped != nil {
		return []acp.SessionConfigSelectOption(*opts.Ungrouped)
	}
	if opts.Grouped == nil {
		return nil
	}
	var out []acp.SessionConfigSelectOption
	for _, g := range *opts.Grouped {
		out = append(out, g.Options...)
	}
	return out
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// allowedProbeCommands maps each permitted executable base name to a
// constant string literal. Spawning must pass one of these literal strings
// to exec.Command so CodeQL's taint tracker can see that the command name
// is not derived from untrusted input — even though the value is
// semantically the same as the base name taken from InferenceConfig.Command.
var allowedProbeCommands = map[string]string{
	"agy_acp_server.par": "agy_acp_server.par",
	"agy_acp_server.exe": "agy_acp_server.exe",
	"auggie":             "auggie",
	"cursor-agent":       "cursor-agent",
	"devin":              "devin",
	"freehand":           "freehand",
	"goose":              "goose",
	"grok":               "grok",
	"hermes":             "hermes",
	"kimi":               "kimi",
	"maki":               "maki",
	"mcode":              "mcode",
	"kiro-cli-chat":      "kiro-cli-chat",
	"mock-agent":         "mock-agent",
	"npx":                "npx",
	"omp":                "omp",
	openCodeCommand:      openCodeCommand,
	"qodercli":           "qodercli",
	"traecli":            "traecli",
	"vibe-acp":           "vibe-acp",
}

// resolveProbeCommand validates and returns a hard-coded executable name for
// the given command. Returns the empty string if the command is not allowed.
//
// An agent launched from an absolute path arrives here carrying the executable
// suffix Windows requires — "mock-agent.exe" — which never matches the bare
// allow-list key, so its probe is refused before it can spawn.
//
// Only ".exe" is trimmed, and only on Windows. That is the suffix the Go build
// emits, so it is the only one an allow-listed binary can arrive with; trimming
// whatever filepath.Ext returns would instead let "mock-agent.cmd" or
// "mock-agent.txt" reach an allow-listed entry. Unix executables carry no such
// convention at all, and trimming there would let "opencode.sh" pass as
// "opencode".
func resolveProbeCommand(name string) string {
	base := filepath.Base(name)
	if resolved, ok := allowedProbeCommands[base]; ok {
		return resolved
	}
	if runtime.GOOS == windowsGOOS {
		if ext := filepath.Ext(base); strings.EqualFold(ext, ".exe") {
			return allowedProbeCommands[strings.TrimSuffix(base, ext)]
		}
	}
	return ""
}

// resolveSpawnCommand returns the executable a probe or inference subprocess
// should spawn, or a non-empty error message when the command is not permitted.
//
// A built-in agent's command is compiled in, so it resolves to the allow-list
// literal and the taint tracker can follow it to exec.Command unchanged.
//
// A custom agent's command cannot: it does not exist until the install
// operator types it in Settings, so no literal can cover it. Refusing it does
// not keep that command from running — the session path spawns the same string
// verbatim (process/manager.go, interactive_lifecycle.go), and agentctl's own
// piped runner accepts an arbitrary command from its request. It only denies
// the agent the capability probe, which is where its models and modes come
// from. The operator who typed the command is the operator who could run it
// directly on the host.
func resolveSpawnCommand(cfg *InferenceConfigDTO) (string, string) {
	return resolveSpawnCommandContext(context.Background(), "", cfg)
}

func resolveSpawnCommandContext(ctx context.Context, agentID string, cfg *InferenceConfigDTO) (string, string) {
	command := cfg.Command[0]
	if cfg.OperatorDefined {
		return command, ""
	}
	if acpcompat.IsAntigravity(agentID) && cfg.AuthPolicy != nil &&
		cfg.AuthPolicy.RuntimeVariant == acpcompat.AntigravityRuntimeCLI {
		if antigravityruntime.IsSelectedCLICommand(ctx, cfg.Command) {
			return command, ""
		}
		return "", "Antigravity CLI command is not the qualified host runtime"
	}
	if filepath.IsAbs(command) {
		if antigravityruntime.IsValidatedServerPath(ctx, command) {
			return command, ""
		}
		if base := filepath.Base(command); base == "agy_acp_server.par" || base == "agy_acp_server.exe" {
			return "", fmt.Sprintf("command %q is not a vetted managed ACP runtime", command)
		}
	}
	resolved := resolveProbeCommand(command)
	if resolved == "" {
		return "", fmt.Sprintf("command %q is not an allowed ACP probe command", command)
	}
	return resolved, ""
}

// resolveACPCommandPrefix validates the optional launcher that wraps an
// already allow-listed ACP agent command. The deployment guard is accepted
// only at its fixed image path: accepting a matching basename from another
// directory would let a caller substitute an untrusted wrapper. Existing
// allow-listed agent commands retain their prior prefix behavior.
func resolveACPCommandPrefix(name string) string {
	if name == kandevAgentGuardPath {
		return kandevAgentGuardPath
	}
	return resolveProbeCommand(name)
}

// stderrTailLimit bounds how much of a spawned agent's stderr reaches the log:
// enough for an npm failure or the head of a panic, small enough that a chatty
// agent cannot flood it.
const stderrTailLimit = 4 << 10

// stderrBuffer collects a spawned agent's stderr.
//
// os/exec copies stderr on its own goroutine. The mutex protects both the
// retained bytes and their first-line boundary while readers take snapshots.
type stderrBuffer struct {
	mu                    sync.Mutex
	buf                   bytes.Buffer
	consentScan           bytes.Buffer
	managedNPMPartial     bytes.Buffer
	managedNPMDiscardLine bool
	managedNPMRaw         bytes.Buffer
	managedNPMRawOverflow bool
	partialFirstLine      bool
	consentOnce           sync.Once
	consentCh             chan string
}

// consent returns the channel that receives the first validated Google consent
// URL observed on stderr.
func (b *stderrBuffer) consent() <-chan string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.consentOnce.Do(func() {
		b.consentCh = make(chan string, 1)
	})
	return b.consentCh
}

func (b *stderrBuffer) emitConsentLocked(line string) {
	if b.consentCh == nil {
		return
	}
	if raw, ok := acpcompat.ParseConsentURL(line); ok {
		select {
		case b.consentCh <- raw:
		default:
		}
		b.consentScan.Reset()
		b.buf.Reset()
		b.buf.WriteString("[antigravity consent URL redacted]\n")
	}
}

func (b *stderrBuffer) redactConsentLocked() {
	text := b.buf.String()
	idx := strings.LastIndexByte(text, '\n')
	if idx < 0 {
		return
	}
	head, tail := text[:idx+1], text[idx+1:]
	redacted := acpcompat.RedactConsentURLs(head)
	if redacted == head && tail == "" {
		return
	}
	b.buf.Reset()
	b.buf.WriteString(redacted)
	b.buf.WriteString(tail)
}

// Write keeps only the trailing stderrTailLimit bytes, so an agent that chatters
// for the length of a probe cannot grow this without bound. Trimming on read
// instead would still have retained every byte the child ever wrote. The full
// length of p is reported as written: a short count means failure to io.Writer,
// and discarding an old prefix is not a failure to record the new bytes.
func (b *stderrBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	written := len(p)
	b.collectManagedNPMDiagnosticLocked(p)
	if len(p) > stderrTailLimit {
		cut := len(p) - stderrTailLimit
		b.partialFirstLine = p[cut-1] != '\n'
		b.buf.Reset()
		p = p[cut:]
	}
	b.buf.Write(p)
	if excess := b.buf.Len() - stderrTailLimit; excess > 0 {
		discarded := b.buf.Next(excess)
		b.partialFirstLine = discarded[len(discarded)-1] != '\n'
	}
	b.consentScan.Write(p)
	if b.consentScan.Len() > 2*stderrTailLimit {
		b.consentScan.Next(b.consentScan.Len() - stderrTailLimit)
	}
	b.emitConsentLocked(b.consentScan.String())
	b.redactConsentLocked()
	return written, nil
}

const maxManagedRuntimeRawNPMDiagnosticBytes = 16 << 10

func (b *stderrBuffer) collectManagedNPMDiagnosticLocked(p []byte) {
	if b.managedNPMRawOverflow {
		return
	}
	if b.managedNPMDiscardLine {
		newline := bytes.IndexByte(p, '\n')
		if newline < 0 {
			return
		}
		p = p[newline+1:]
		b.managedNPMDiscardLine = false
	}
	combined := make([]byte, 0, b.managedNPMPartial.Len()+len(p))
	combined = append(combined, b.managedNPMPartial.Bytes()...)
	combined = append(combined, p...)
	b.managedNPMPartial.Reset()
	for {
		newline := bytes.IndexByte(combined, '\n')
		if newline < 0 {
			break
		}
		line := strings.TrimSuffix(string(combined[:newline]), "\r")
		if isManagedNPMEvidenceLine(line) {
			if b.managedNPMRaw.Len()+len(line)+1 > maxManagedRuntimeRawNPMDiagnosticBytes {
				b.managedNPMRawOverflow = true
				b.managedNPMRaw.Reset()
				b.managedNPMPartial.Reset()
				return
			}
			b.managedNPMRaw.WriteString(line)
			b.managedNPMRaw.WriteByte('\n')
		}
		combined = combined[newline+1:]
	}
	if len(combined) > maxManagedRuntimeRawNPMDiagnosticBytes {
		b.managedNPMDiscardLine = true
		if looksLikeManagedNPMEvidencePrefix(combined) {
			b.managedNPMRawOverflow = true
			b.managedNPMRaw.Reset()
		}
		return
	}
	b.managedNPMPartial.Write(combined)
}

func isManagedNPMEvidenceLine(line string) bool {
	lower := strings.ToLower(strings.TrimSpace(line))
	return strings.HasPrefix(lower, "npm error code ") || strings.HasPrefix(lower, "npm err! code ") ||
		strings.HasPrefix(lower, "npm error syscall ") || strings.HasPrefix(lower, "npm err! syscall ") ||
		strings.HasPrefix(lower, "npm error path ") || strings.HasPrefix(lower, "npm err! path ")
}

func looksLikeManagedNPMEvidencePrefix(line []byte) bool {
	lower := strings.ToLower(string(line))
	return strings.HasPrefix(lower, "npm error ") || strings.HasPrefix(lower, "npm err! ")
}

func (b *stderrBuffer) managedNPMDiagnosticSnapshot() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	partialDiagnostic := looksLikeManagedNPMEvidencePrefix(b.managedNPMPartial.Bytes())
	return strings.TrimSpace(b.managedNPMRaw.String()), !b.managedNPMRawOverflow && !b.managedNPMDiscardLine && !partialDiagnostic
}

// tail returns what was retained, trimmed — the end of the output rather than
// the beginning, because what a dying process printed last is what explains it.
// It is a best-effort snapshot: the child may still be writing while its process
// group is torn down, so the tail can be short or empty.
func (b *stderrBuffer) tail() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return acpcompat.RedactConsentURLs(strings.TrimSpace(b.buf.String()))
}

// probeTails keeps classification and complete-line log input on one snapshot.
// A partial first line can contain a credential separated from its key by a cut.
func (b *stderrBuffer) probeTails() (string, string) {
	b.mu.Lock()
	raw := b.buf.String()
	partial := b.partialFirstLine
	b.mu.Unlock()
	logTail := raw
	if partial {
		_, logTail, _ = strings.Cut(logTail, "\n")
	}
	return acpcompat.RedactConsentURLs(strings.TrimSpace(raw)), acpcompat.RedactConsentURLs(strings.TrimSpace(logTail))
}

// describeACPFailure names an expired or cancelled context as the cause instead
// of reporting whatever the SDK saw on the wire.
//
// When the deadline fires, cleanup kills the child's process group; the ACP
// client then hits EOF on stdout and returns "peer disconnected before
// response". That makes a plain timeout indistinguishable from an agent that
// crashed — two failures calling for opposite responses, one of which is to
// wait longer and the other to go read the agent's own output.
func describeACPFailure(ctx context.Context, phase string, err error) error {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fmt.Errorf("ACP %s timed out: %w", phase, ctx.Err())
	case errors.Is(ctx.Err(), context.Canceled):
		return fmt.Errorf("ACP %s cancelled: %w", phase, ctx.Err())
	default:
		return fmt.Errorf("ACP %s failed: %w", phase, err)
	}
}

// clientCapabilitiesForInference builds the probe/inference client capabilities,
// advertising the ACP gateway auth capability when a provider gateway is
// configured so the agent accepts the follow-up authenticate call.
func clientCapabilitiesForInference(agentID string, gw *acpprovider.GatewayAuth) acp.ClientCapabilities {
	caps := acp.ClientCapabilities{Meta: acpcompat.ClientCapabilityMeta(agentID, nil)}
	if gw != nil {
		caps.Auth = acp.AuthCapabilities{Meta: acpprovider.ClientAuthMeta()}
	}
	return caps
}

// inferenceClientInfo keeps the provider-specific wire identity while leaving
// every other agent on its existing name.
func inferenceClientInfo(agentID, fallbackName string, policy *acpcompat.AuthPolicy) *acp.Implementation {
	if name, version := acpcompat.ClientInfoForLaunch(agentID, policy); name != "" {
		return &acp.Implementation{Name: name, Version: version}
	}
	return &acp.Implementation{Name: fallbackName, Version: "1.0.0"}
}

func probeAuthFailure(agentID string, initResp acp.InitializeResponse, err error) (*ProbeResponse, error) {
	message := err.Error()
	if !isAuthRequiredError(err) {
		var rpc *acp.RequestError
		if !errors.As(err, &rpc) || rpc.Code != -32000 {
			return nil, err
		}
		message = rpc.Message
	}
	out := buildInitProbeFields(agentID, initResp)
	out.Success = false
	out.FailureCode = ProbeFailureAuthenticationRequired
	out.Error = message
	return out, &probeAuthRequiredError{response: out}
}

// applyInferenceGatewayAuth authenticates an ephemeral probe/inference session
// against a Kandev-configured OpenAI-compatible provider right after initialize.
// It is a no-op unless a gateway is configured; a failure aborts rather than
// letting the subprocess fall back to its built-in vendor endpoint.
func applyInferenceGatewayAuth(ctx context.Context, conn *acp.ClientSideConnection, gw *acpprovider.GatewayAuth) error {
	if gw == nil {
		return nil
	}
	if _, err := conn.Authenticate(ctx, acp.AuthenticateRequest{
		MethodId: acp.AuthMethodId(gw.MethodID),
		Meta:     gw.Meta,
	}); err != nil {
		return fmt.Errorf("OpenAI-compatible provider authentication failed: %w", err)
	}
	return nil
}

// upstreamStatusLineRE matches a recognizable HTTP status line in a child's
// stderr tail (e.g. "HTTP 401", "status: 403", "429 Too Many Requests"). An
// allowlist of shapes keeps free-text stderr out of the client payload.
var upstreamStatusLineRE = regexp.MustCompile(`(?i)\b(?:HTTP[/ ]?[\d.]*\s*)?(?:status[:= ]+)?([45]\d\d)\b(?:\s+[A-Za-z][A-Za-z ]{2,40})?`)

// withUpstreamHint appends a sanitized upstream status indication to a failed
// probe/inference error when the call was routed through a provider gateway, so
// a provider 401/403/429 is legible instead of only "peer disconnected". The
// bearer key and any tmp paths are stripped; nothing is appended when no status
// line is recognizable.
func withUpstreamHint(err error, gw *acpprovider.GatewayAuth, stderrTail string) string {
	msg := err.Error()
	if gw == nil || stderrTail == "" {
		return msg
	}
	hint := upstreamStatusLineRE.FindString(scrubTmpPaths(stderrTail))
	hint = strings.TrimSpace(hint)
	if hint == "" {
		return msg
	}
	return fmt.Sprintf("%s (provider responded: %s)", msg, hint)
}

func sanitizeProfileProbeFailure(err error, stderr string) (string, ProbeFailureCode) {
	combined := strings.ToLower(err.Error() + " " + stderr)
	for _, marker := range []string{"unauthorized", "authentication", "login required", "api key", "credential"} {
		if strings.Contains(combined, marker) {
			return "agent authentication is required", ProbeFailureAuthenticationRequired
		}
	}
	return "profile capability probe failed", ""
}

var tmpPathRE = regexp.MustCompile(`(?:/tmp|/var/folders|[A-Za-z]:\\[^\s"']*Temp)[^\s"']*`)

func scrubTmpPaths(s string) string {
	return tmpPathRE.ReplaceAllString(s, "<path>")
}

// sanitizeEnvForAgent returns a child-process environment with agent-declared
// variables (InferenceConfigDTO.StripEnv) removed. Applied to one-shot
// probe/inference subprocesses; the persistent session path strips in
// process.Manager.buildAdapterConfig instead.
func sanitizeEnvForAgent(cfg *InferenceConfigDTO) []string {
	return sanitizeACPEnvForAgent("", cfg)
}

func sanitizeACPEnvForAgent(agentID string, cfg *InferenceConfigDTO) []string {
	env := os.Environ()
	if cfg != nil {
		for key, value := range cfg.Env {
			env = RemoveEnvEntry(env, key)
			env = append(env, key+"="+value)
		}
		env = acpcompat.PrepareZCodeEnv(agentID, env)
		for _, key := range cfg.StripEnv {
			env = RemoveEnvEntry(env, key)
		}
	}
	env = launchwrapper.StripAgentDebugSettings(env)
	return launchwrapper.StripControlCredentials(env)
}

// RemoveEnvEntry removes all entries for the given key from the env slice.
// Used to ensure a variable is truly absent (not just empty) in the child
// process environment — some programs distinguish unset from empty string.
func RemoveEnvEntry(env []string, key string) []string {
	prefix := key + "="
	next := make([]string, 0, len(env))
	for _, e := range env {
		if !strings.HasPrefix(e, prefix) {
			next = append(next, e)
		}
	}
	return next
}

// buildACPCommand builds the command arguments for ACP inference. The model
// parameter is a no-op for ACP-first agents (they have no ModelFlag); model
// selection is applied through the ACP session after session/new instead.
func buildACPCommand(cfg *InferenceConfigDTO, model string) []string {
	args := make([]string, len(cfg.Command))
	copy(args, cfg.Command)

	if model != "" && len(cfg.ModelFlag) > 0 {
		for _, part := range cfg.ModelFlag {
			args = append(args, strings.ReplaceAll(part, "{model}", model))
		}
	}

	return args
}

var piVersionBannerLineRE = regexp.MustCompile(`^\s*pi v\d+\.\d+\.\d+\s*$`)

// sanitizeInferenceChunk removes known non-content banner lines emitted by
// some CLIs (e.g. pi-acp printing "pi vX.Y.Z") so utility outputs like
// commit-message generation only contain model response content.
// Note: pi-acp is always launched via "npx" (see PiACP.InferenceConfig),
// so "npx" is the allowedProbeCommand entry that gates execution here.
func sanitizeInferenceChunk(chunk string) string {
	if chunk == "" {
		return ""
	}
	lines := strings.Split(chunk, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if piVersionBannerLineRE.MatchString(line) {
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return ""
	}
	return strings.Join(kept, "\n")
}
