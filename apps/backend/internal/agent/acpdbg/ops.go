package acpdbg

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/acpcompat"
)

// methodSessionUpdate is the ACP notification an agent streams for every
// message chunk, tool call, and replayed history entry.
const methodSessionUpdate = "session/update"

// IsAuthErrorMessage is a coarse substring heuristic mirroring
// hostutility.isAuthError. ACP auth failures bubble up as plain-text
// JSON-RPC errors without a distinct code, so we match obvious markers so
// callers can route the user to the login flow; anything unmatched stays
// as a generic failure.
func IsAuthErrorMessage(s string) bool {
	lower := strings.ToLower(s)
	for _, needle := range []string{"auth", "login", "unauthorized", "credential", "api key", "token"} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

// ProbeResult is the parsed summary of a successful probe. It mirrors the
// high-level fields we extract from `initialize` and `session/new` so the
// CLI's `matrix` summary and the skill don't have to re-parse JSONL.
type ProbeResult struct {
	RequestedVersion int
	ProtocolVersion  int
	AgentName        string
	AgentVersion     string
	AuthMethods      []string
	Models           []string
	CurrentModelID   string
	Modes            []string
	CurrentModeID    string
	SessionID        string
	MCPHTTP          bool
	MCPSSE           bool
	modelConfigID    string
	modeConfigID     string
}

// MCPProbeResult describes what was delivered to an agent separately from
// what the injected sentinel observed. An unobserved sentinel is normal for
// agents which defer MCP connections or do not support the supplied transport.
type MCPProbeResult struct {
	ProbeResult
	Delivered bool
	Sentinel  MCPSentinelSummary
}

// Probe runs the minimum ACP handshake: initialize → session/new → close.
// Returns a parsed summary, or an error describing where the handshake
// broke. The runner's JSONL file captures the full wire payload regardless
// of the outcome.
func Probe(ctx context.Context, r *Runner) (*ProbeResult, error) {
	initResp, err := sendInitialize(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	if err := sendAntigravityAuthIfNeeded(ctx, r, initResp); err != nil {
		return nil, fmt.Errorf("authenticate: %w", err)
	}

	newResp, err := sendSessionNew(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("session/new: %w", err)
	}

	return r.probeResult(initResp, newResp), nil
}

// MCPProbe runs initialize and injects a short-lived HTTP sentinel into
// session/new. The caller's timeout bounds both ACP delivery and observation.
func MCPProbe(ctx context.Context, r *Runner) (*MCPProbeResult, error) {
	initResp, err := sendInitialize(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	if err := sendAntigravityAuthIfNeeded(ctx, r, initResp); err != nil {
		return nil, fmt.Errorf("authenticate: %w", err)
	}
	if r.cfg.ProtocolVersion == 2 && !buildProbeResult(initResp, nil).MCPHTTP {
		return nil, errors.New("ACP v2 peer did not advertise HTTP MCP support")
	}
	sentinel := NewMCPSentinel(r.rec)
	defer sentinel.Close()
	newResp, err := sendSessionNewWithMCP(ctx, r, []any{map[string]any{
		"name":    "acpdbg-sentinel",
		"type":    "http",
		"url":     sentinel.URL(),
		"headers": []any{},
	}})
	if err != nil {
		return nil, fmt.Errorf("session/new: %w", err)
	}
	result := &MCPProbeResult{
		ProbeResult: *r.probeResult(initResp, newResp),
		Delivered:   true,
	}
	// Give an asynchronously connecting agent a small, bounded opportunity to
	// reach the sentinel without turning missing traffic into a failure.
	wait := time.NewTimer(750 * time.Millisecond)
	defer wait.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-wait.C:
	}
	result.Sentinel = sentinel.Summary()
	return result, nil
}

// PromptOptions configures the Prompt operation.
type PromptOptions struct {
	Model  string // if non-empty, set through a model config option or the legacy method
	Mode   string // if non-empty, set via session/set_mode
	Prompt string // required — text body of the session/prompt request
	// Linger, when > 0, keeps the session open after session/prompt returns
	// its stopReason and drains (recording, auto-replying to) any further
	// out-of-band frames the agent pushes. This is how we observe a delayed
	// async subagent result delivered on the same session after end_turn.
	Linger time.Duration
}

// PromptResult holds the text response collected from session/update
// message_chunks while session/prompt is running.
type PromptResult struct {
	ProbeResult
	Text string
}

// SessionLoadOptions configures a session/load operation and an optional
// prompt used to verify the loaded session's effective workspace.
type SessionLoadOptions struct {
	SessionID string
	Prompt    string
}

// SessionLoadResult holds the loaded session metadata and optional response.
type SessionLoadResult struct {
	ProbeResult
	Text string
}

// Prompt runs the full prompt round-trip: initialize → session/new →
// [set_model] → [set_mode] → session/prompt → drain updates until the
// prompt response arrives.
func Prompt(ctx context.Context, r *Runner, opts PromptOptions) (*PromptResult, error) {
	if opts.Prompt == "" {
		return nil, errors.New("prompt is required")
	}
	probe, err := Probe(ctx, r)
	if err != nil {
		return nil, err
	}

	if probe.ProtocolVersion == 2 {
		if err := applyV2Selections(ctx, r, probe, opts); err != nil {
			return nil, err
		}
	} else if err := applyV1Selections(ctx, r, probe, opts); err != nil {
		return nil, err
	}

	text, err := sendPromptAndCollect(ctx, r, probe.SessionID, opts.Prompt)
	if err != nil {
		return nil, fmt.Errorf("session/prompt: %w", err)
	}
	if opts.Linger > 0 {
		lingerAfterPrompt(ctx, r, opts.Linger)
	}
	return &PromptResult{ProbeResult: *probe, Text: text}, nil
}

func applyV1Selections(ctx context.Context, r *Runner, probe *ProbeResult, opts PromptOptions) error {
	if opts.Model != "" {
		if err := sendModelSelection(ctx, r, probe.SessionID, opts.Model, probe.modelConfigID); err != nil {
			return fmt.Errorf("model selection: %w", err)
		}
	}
	if opts.Mode != "" {
		if err := sendSetMode(ctx, r, probe.SessionID, opts.Mode); err != nil {
			return fmt.Errorf("session/set_mode: %w", err)
		}
	}

	return nil
}

// lingerAfterPrompt keeps draining out-of-band frames for the given duration
// after session/prompt has already returned its stopReason. Every frame is
// still recorded by the read loop, and NextOOB auto-replies to any
// agent-initiated request so the agent does not hang; a native human question
// stops the drain without a response. This exists to capture a
// delayed async update (e.g. Cursor pushing a background subagent result on the
// same session after end_turn). We swallow the terminal error: a deadline or a
// child that exits first are both expected ways to stop lingering.
func lingerAfterPrompt(ctx context.Context, r *Runner, d time.Duration) {
	lingerCtx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	// Never returns true, so it drains until the linger deadline or EOF.
	_ = r.DrainOOBUntil(lingerCtx, func(Frame) bool { return false })
}

// SessionLoad runs initialize → session/load → [session/prompt].
func SessionLoad(ctx context.Context, r *Runner, opts SessionLoadOptions) (*SessionLoadResult, error) {
	if opts.SessionID == "" {
		return nil, errors.New("session-id is required")
	}
	initResp, err := sendInitialize(ctx, r)
	if err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	if err := sendAntigravityAuthIfNeeded(ctx, r, initResp); err != nil {
		return nil, fmt.Errorf("authenticate: %w", err)
	}
	resp, err := loadSession(ctx, r, opts.SessionID)
	if err != nil {
		return nil, err
	}
	result := &SessionLoadResult{ProbeResult: *r.probeResult(initResp, resp)}
	if result.SessionID == "" {
		result.SessionID = opts.SessionID
	}
	if opts.Prompt == "" {
		return result, nil
	}
	result.Text, err = sendPromptAndCollect(ctx, r, opts.SessionID, opts.Prompt)
	if err != nil {
		return nil, fmt.Errorf("session/prompt: %w", err)
	}
	return result, nil
}

func loadSession(ctx context.Context, r *Runner, sessionID string) (Frame, error) {
	method := "session/load"
	params := sessionLoadParams(sessionID, r.cfg.Workdir)
	if r.cfg.ProtocolVersion == 2 {
		method = "session/resume"
		params["replayFrom"] = map[string]any{"type": "start"}
	}
	resp, err := sessionSetup(ctx, r, method, params)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	if r.cfg.ProtocolVersion == 2 {
		if err := awaitV2Replay(ctx, r, sessionID); err != nil {
			return nil, fmt.Errorf("session/resume replay: %w", err)
		}
	}
	return resp, nil
}

func sessionLoadParams(sessionID, workdir string) map[string]any {
	return map[string]any{
		"sessionId":  sessionID,
		"cwd":        workdir,
		"mcpServers": []any{},
	}
}

// --- JSON-RPC helpers ---

func sendInitialize(ctx context.Context, r *Runner) (Frame, error) {
	variant := acpcompat.AntigravityRuntimeForCommand(r.cfg.Command)
	params := initializeParamsForRuntime(r.cfg.AgentID, r.cfg.ClientCapabilities, r.cfg.AIRCapabilities, variant)
	if r.cfg.ProtocolVersion == 2 {
		params = initializeV2Params(r.cfg)
	}
	resp, err := rpcRequest(ctx, r, "initialize", params)
	result, _ := resp["result"].(map[string]any)
	version, _ := result["protocolVersion"].(float64)
	if err == nil && r.cfg.ProtocolVersion == 2 {
		err = validateV2Initialize(result)
	}
	_ = r.rec.Meta("initialize", map[string]any{
		"requested_version": r.cfg.ProtocolVersion, "selected_version": version, "success": err == nil,
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// sendAntigravityAuthIfNeeded explicitly selects the personal subscription
// before session/new or session/load for a registered Antigravity debugger
// run. Raw --exec runs keep their existing diagnostic behavior.
func sendAntigravityAuthIfNeeded(ctx context.Context, r *Runner, initResp Frame) error {
	if r.cfg.ProtocolVersion == 2 || r.cfg.AgentID != acpcompat.AntigravityAgentID {
		return nil
	}
	if acpcompat.AntigravityRuntimeForCommand(r.cfg.Command) == acpcompat.AntigravityRuntimeCLI {
		return nil
	}
	if !antigravityAuthMethodAdvertised(initResp) {
		return errors.New("antigravity did not advertise oauth-personal")
	}
	req, _ := r.Framer().NewRequest("authenticate", map[string]any{
		"methodId": acpcompat.AntigravityPersonalAuthMethod,
	})
	resp, err := r.Request(ctx, req)
	if err != nil {
		return err
	}
	if errMap, ok := resp["error"].(map[string]any); ok {
		return fmt.Errorf("%v", errMap["message"])
	}
	return nil
}

func antigravityAuthMethodAdvertised(initResp Frame) bool {
	result, _ := initResp["result"].(map[string]any)
	methods, _ := result["authMethods"].([]any)
	for _, raw := range methods {
		method, _ := raw.(map[string]any)
		if method["id"] == acpcompat.AntigravityPersonalAuthMethod {
			return true
		}
	}
	return false
}

// initializeParams merges custom and AIR capabilities with the baseline client
// capabilities used by the debugger.
func initializeParams(clientCapabilities map[string]any, airCapabilities []string) map[string]any {
	return initializeParamsForAgent("", clientCapabilities, airCapabilities)
}

// initializeParamsForAgent keeps the registered Antigravity debugger on the
// same wire identity as a live product session.
func initializeParamsForAgent(agentID string, clientCapabilities map[string]any, airCapabilities []string) map[string]any {
	return initializeParamsForRuntime(agentID, clientCapabilities, airCapabilities, acpcompat.AntigravityRuntimeStandalone)
}

func initializeParamsForRuntime(agentID string, clientCapabilities map[string]any, airCapabilities []string, variant string) map[string]any {
	capabilities := map[string]any{
		"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
		"terminal": false,
	}
	capabilities = mergeCapabilityObjects(capabilities, clientCapabilities)
	if len(airCapabilities) > 0 {
		capabilities = mergeCapabilityObjects(capabilities, map[string]any{
			"_meta": map[string]any{
				"jetbrains": map[string]any{
					"air": map[string]any{
						"version":      1,
						"capabilities": airCapabilities,
					},
				},
			},
		})
	}
	return map[string]any{
		"protocolVersion":    1,
		"clientInfo":         acpdbgClientInfo(agentID, variant),
		"clientCapabilities": capabilities,
	}
}

func acpdbgClientInfo(agentID, variant string) map[string]any {
	policy := acpcompat.AntigravityAuthPolicyForRuntime(variant, "", false)
	if name, version := acpcompat.ClientInfoForLaunch(agentID, policy); name != "" {
		return map[string]any{"name": name, "version": version}
	}
	return map[string]any{"name": "acpdbg", "version": "0.1.0"}
}

func mergeCapabilityObjects(base, override map[string]any) map[string]any {
	merged := make(map[string]any, len(base)+len(override))
	for key, value := range base {
		merged[key] = cloneCapabilityValue(value)
	}
	for key, value := range override {
		baseObject, baseIsObject := merged[key].(map[string]any)
		overrideObject, overrideIsObject := value.(map[string]any)
		if baseIsObject && overrideIsObject {
			merged[key] = mergeCapabilityObjects(baseObject, overrideObject)
			continue
		}
		merged[key] = cloneCapabilityValue(value)
	}
	return merged
}

func cloneCapabilityValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return mergeCapabilityObjects(nil, typed)
	case []any:
		cloned := make([]any, len(typed))
		for i, item := range typed {
			cloned[i] = cloneCapabilityValue(item)
		}
		return cloned
	case []string:
		return append([]string(nil), typed...)
	default:
		return value
	}
}

func sendSessionNew(ctx context.Context, r *Runner) (Frame, error) {
	return sendSessionNewWithMCP(ctx, r, []any{})
}

func sendSessionNewWithMCP(ctx context.Context, r *Runner, mcpServers []any) (Frame, error) {
	return sessionSetup(ctx, r, "session/new", map[string]any{
		"cwd":        r.cfg.Workdir,
		"mcpServers": mcpServers,
	})
}

func sessionSetup(ctx context.Context, r *Runner, method string, params map[string]any) (Frame, error) {
	resp, err := rpcRequest(ctx, r, method, params)
	_ = r.rec.Meta("session_setup", map[string]any{"method": method, "success": err == nil})
	return resp, err
}

func rpcRequest(ctx context.Context, r *Runner, method string, params map[string]any) (Frame, error) {
	req, _ := r.Framer().NewRequest(method, params)
	resp, err := r.Request(ctx, req)
	if err != nil {
		return nil, err
	}
	if errMap, ok := resp["error"].(map[string]any); ok {
		return resp, fmt.Errorf("%v", errMap["message"])
	}
	return resp, nil
}

func sendSetModel(ctx context.Context, r *Runner, sessionID, modelID string) error {
	req, _ := r.Framer().NewRequest("session/set_model", map[string]any{
		"sessionId": sessionID,
		"modelId":   modelID,
	})
	resp, err := r.Request(ctx, req)
	if err != nil {
		return err
	}
	if errMap, ok := resp["error"].(map[string]any); ok {
		return fmt.Errorf("%v", errMap["message"])
	}
	return nil
}

var errACPMethodNotFound = errors.New("ACP method not found")

func sendModelSelection(ctx context.Context, r *Runner, sessionID, modelID, configID string) error {
	if configID != "" {
		if err := sendSetConfigOption(ctx, r, sessionID, configID, modelID); err == nil {
			return nil
		} else if !errors.Is(err, errACPMethodNotFound) {
			return err
		}
	}
	return sendSetModel(ctx, r, sessionID, modelID)
}

func sendSetConfigOption(ctx context.Context, r *Runner, sessionID, configID, value string) error {
	req, _ := r.Framer().NewRequest("session/set_config_option", map[string]any{
		"sessionId": sessionID,
		"configId":  configID,
		"value":     value,
	})
	resp, err := r.Request(ctx, req)
	if err != nil {
		return err
	}
	if errMap, ok := resp["error"].(map[string]any); ok {
		if code, ok := errMap["code"].(float64); ok && int(code) == -32601 {
			return errACPMethodNotFound
		}
		return fmt.Errorf("%v", errMap["message"])
	}
	return nil
}

func sendSetMode(ctx context.Context, r *Runner, sessionID, modeID string) error {
	req, _ := r.Framer().NewRequest("session/set_mode", map[string]any{
		"sessionId": sessionID,
		"modeId":    modeID,
	})
	resp, err := r.Request(ctx, req)
	if err != nil {
		return err
	}
	if errMap, ok := resp["error"].(map[string]any); ok {
		return fmt.Errorf("%v", errMap["message"])
	}
	return nil
}

func sendPromptAndCollect(ctx context.Context, r *Runner, sessionID, prompt string) (string, error) {
	if r.cfg.ProtocolVersion == 2 {
		return promptV2(ctx, r, sessionID, prompt)
	}
	req, promptID := r.Framer().NewRequest("session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt": []any{
			map[string]any{"type": "text", "text": prompt},
		},
	})

	// We can't use r.Request here because we want to drain update
	// notifications while waiting for the response. Write directly and
	// loop on the OOB channel + a pending response future.
	var text strings.Builder

	// drain consumes everything currently queued. Frames that arrived before
	// the prompt was written are answered but never collected: a session/load
	// replay leaves the whole conversation history queued, and folding that
	// into the prompt's text would return the transcript instead of the reply.
	// It reports true when it stopped at a native human question, which must
	// stay unanswered.
	drain := func(collect bool) bool {
		for {
			frame, ok, _ := r.popOOB()
			if !ok {
				return false
			}
			if isHumanQuestionFrame(r.cfg.AgentID, frame) {
				// The frame is already recorded. Writing any response would
				// invent the user's answer, so stop the capture instead.
				return true
			}
			// Agent-initiated request: auto-reply so it doesn't hang.
			if frame.Method() != "" && frame.ID() != nil {
				reply := NewMethodNotFound(frame.ID(), frame.Method())
				_ = r.rec.Sent(reply)
				_ = r.framer.Write(reply)
				continue
			}
			if collect && frame.Method() == methodSessionUpdate {
				if chunk := extractTextChunk(frame); chunk != "" {
					text.WriteString(chunk)
				}
			}
		}
	}

	if drain(false) {
		return text.String(), ErrHumanQuestionPending
	}
	if err := r.rec.Sent(req); err != nil {
		return "", err
	}

	respCh, err := r.registerPending(promptID)
	if err != nil {
		return "", err
	}
	// Every exit path drops the waiter, including the ones that give up before
	// a response arrives, so the map does not accumulate dead entries.
	defer func() {
		r.mu.Lock()
		delete(r.pending, promptID)
		r.mu.Unlock()
	}()

	if err := r.framer.Write(req); err != nil {
		return "", err
	}

	for {
		if drain(true) {
			return text.String(), ErrHumanQuestionPending
		}

		select {
		case resp, ok := <-respCh:
			if !ok {
				// The read loop closed our waiter: the child died or the
				// runner is shutting down. Without this check the nil frame
				// would read as a successful, empty response.
				r.mu.Lock()
				readErr := r.readLoopEr
				r.mu.Unlock()
				if readErr == nil {
					readErr = io.EOF
				}
				return text.String(), fmt.Errorf("read loop exited: %w", readErr)
			}
			// The read loop is serial and the agent emits every chunk before
			// the response, so anything left queued belongs to this prompt.
			if drain(true) {
				return text.String(), ErrHumanQuestionPending
			}
			if errMap, ok := resp["error"].(map[string]any); ok {
				return text.String(), fmt.Errorf("%v", errMap["message"])
			}
			return text.String(), nil
		case <-r.oobWake:
		case <-ctx.Done():
			return text.String(), ctx.Err()
		}
	}
}

// extractTextChunk pulls an `agentMessageChunk.content.text.text` value out
// of a session/update notification, if present. ACP's session/update is a
// tagged variant; we walk the structure defensively.
func extractTextChunk(frame Frame) string {
	params, ok := frame["params"].(map[string]any)
	if !ok {
		return ""
	}
	update, ok := params["update"].(map[string]any)
	if !ok {
		return ""
	}
	// Variant 1: { "sessionUpdate": "agent_message_chunk", "content": {...} }
	if kind, _ := update["sessionUpdate"].(string); kind == "agent_message_chunk" {
		if content, ok := update["content"].(map[string]any); ok {
			if t, ok := content["text"].(string); ok {
				return t
			}
		}
	}
	// Variant 2 (older SDKs): { "agentMessageChunk": { "content": {...} } }
	return extractVariant2Text(update)
}

func extractVariant2Text(update map[string]any) string {
	chunk, ok := update["agentMessageChunk"].(map[string]any)
	if !ok {
		return ""
	}
	content, ok := chunk["content"].(map[string]any)
	if !ok {
		return ""
	}
	if inner, ok := content["text"].(map[string]any); ok {
		if t, ok := inner["text"].(string); ok {
			return t
		}
	}
	if t, ok := content["text"].(string); ok {
		return t
	}
	return ""
}

func buildProbeResult(initResp, newResp Frame) *ProbeResult {
	out := &ProbeResult{}
	if initResult, ok := initResp["result"].(map[string]any); ok {
		parseInitResult(initResult, out)
	}
	if newResult, ok := newResp["result"].(map[string]any); ok {
		parseSessionResult(newResult, out)
	}
	return out
}

func (r *Runner) probeResult(initResp, sessionResp Frame) *ProbeResult {
	out := buildProbeResult(initResp, sessionResp)
	if out.ProtocolVersion != 2 {
		if initResult, ok := initResp["result"].(map[string]any); ok {
			meta, _ := initResult["_meta"].(map[string]any)
			out.AgentVersion = acpcompat.ObservedAgentVersion(r.cfg.AgentID, out.AgentVersion, meta)
		}
	}
	out.RequestedVersion = r.cfg.ProtocolVersion
	return out
}

func parseInitResult(initResult map[string]any, out *ProbeResult) {
	if pv, ok := initResult["protocolVersion"].(float64); ok {
		out.ProtocolVersion = int(pv)
	}
	if out.ProtocolVersion == 2 {
		parseV2InitResult(initResult, out)
		return
	}
	if info, ok := initResult["agentInfo"].(map[string]any); ok {
		out.AgentName, _ = info["name"].(string)
		out.AgentVersion, _ = info["version"].(string)
	}
	if methods, ok := initResult["authMethods"].([]any); ok {
		out.AuthMethods = extractStringField(methods, "id")
	}
	capabilities, ok := initResult["agentCapabilities"].(map[string]any)
	if !ok {
		capabilities, ok = initResult["capabilities"].(map[string]any)
	}
	if ok {
		if mcp, ok := capabilities["mcpCapabilities"].(map[string]any); ok {
			out.MCPHTTP, _ = mcp["http"].(bool)
			out.MCPSSE, _ = mcp["sse"].(bool)
		}
	}
}

func parseSessionResult(newResult map[string]any, out *ProbeResult) {
	out.SessionID, _ = newResult["sessionId"].(string)
	if out.ProtocolVersion == 2 {
		out.modelConfigID = extractV2ConfigID(newResult, "model")
		out.modeConfigID = extractV2ConfigID(newResult, "mode")
		out.CurrentModelID, out.Models = extractSelectConfigOption(newResult, "model")
		out.CurrentModeID, out.Modes = extractSelectConfigOption(newResult, "mode")
		return
	}
	out.modelConfigID = extractModelConfigOptionID(newResult)
	if models, ok := newResult["models"].(map[string]any); ok {
		out.CurrentModelID, _ = models["currentModelId"].(string)
		if avail, ok := models["availableModels"].([]any); ok {
			out.Models = extractStringField(avail, "modelId")
		}
	} else {
		out.CurrentModelID, out.Models = extractSelectConfigOption(newResult, "model")
	}
	if modes, ok := newResult["modes"].(map[string]any); ok {
		out.CurrentModeID, _ = modes["currentModeId"].(string)
		if avail, ok := modes["availableModes"].([]any); ok {
			out.Modes = extractStringField(avail, "id")
		}
	} else {
		out.CurrentModeID, out.Modes = extractSelectConfigOption(newResult, "mode")
	}
}

func extractModelConfigOptionID(newResult map[string]any) string {
	options, ok := newResult["configOptions"].([]any)
	if !ok {
		return ""
	}
	for _, item := range options {
		option, ok := item.(map[string]any)
		if !ok || option["type"] != "select" || option["category"] != "model" {
			continue
		}
		if id, ok := option["id"].(string); ok && id != "" {
			return id
		}
	}
	return ""
}

func extractSelectConfigOption(newResult map[string]any, category string) (string, []string) {
	opts, ok := newResult["configOptions"].([]any)
	if !ok {
		return "", nil
	}
	for _, item := range opts {
		opt, ok := item.(map[string]any)
		if !ok || opt["category"] != category || opt["type"] != "select" {
			continue
		}
		current, _ := opt["currentValue"].(string)
		return current, extractConfigOptionValues(opt["options"])
	}
	return "", nil
}

func extractConfigOptionValues(raw any) []string {
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if v, ok := m["value"].(string); ok {
			out = append(out, v)
			continue
		}
		if nested, ok := m["options"].([]any); ok {
			out = append(out, extractStringField(nested, "value")...)
		}
	}
	return out
}

// extractStringField pulls a string field from each map entry in the list.
func extractStringField(list []any, field string) []string {
	var out []string
	for _, item := range list {
		mm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if v, ok := mm[field].(string); ok {
			out = append(out, v)
		}
	}
	return out
}
