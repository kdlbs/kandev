package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/google/uuid"
)

const previewHistoryDirectory = "kandev-mock-acp-v2"

func previewHistoryPath(session wire.SessionID) string {
	return filepath.Join(os.TempDir(), previewHistoryDirectory, string(session)+".json")
}

// mockACPV2OptInEnv keeps ordinary E2E fixtures on the legacy mock-agent
// transport. Specs that exercise automatic ACP v2 negotiation set this in the
// launched agent environment; a fixture without it answers as a legacy peer so
// the host exercises its one-time fresh v1 fallback.
const mockACPV2OptInEnv = "E2E_MOCK_AGENT_ACP_V2"

func mockACPV2Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(mockACPV2OptInEnv))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func legacyACPInitializeResponse() acp.InitializeResponse {
	return acp.InitializeResponse{
		ProtocolVersion: acp.ProtocolVersionNumber,
		AgentInfo:       &acp.Implementation{Name: "mock-agent", Version: "1.0.0"},
	}
}

func inspectMockACPVersion(input io.Reader) (uint16, io.Reader) {
	buffered := bufio.NewReader(input)
	first, _ := buffered.ReadBytes('\n')
	var message struct {
		Method string `json:"method"`
		Params struct {
			ProtocolVersion uint16 `json:"protocolVersion"`
		} `json:"params"`
	}
	version := uint16(1)
	if json.Unmarshal(first, &message) == nil && message.Method == "initialize" {
		version = message.Params.ProtocolVersion
	}
	return version, io.MultiReader(bytes.NewReader(first), buffered)
}

type previewHistoryEntry struct{ ID, Text string }

type previewFixture struct {
	conn                 *acp.Connection
	inner                *mockAgent
	innerConn            *previewV2Conn
	ready                chan struct{}
	mu                   sync.Mutex
	ioMu                 sync.Mutex
	lifecycleCtx         context.Context
	lifecycleCancel      context.CancelFunc
	session              wire.SessionID
	path                 string
	history              []previewHistoryEntry
	busy                 bool
	activeInner          bool
	cancellableTerminals map[wire.TerminalID]bool
}

func runACPPreviewFixture(stdin io.Reader, stdout io.Writer, model string) {
	lifecycleCtx, lifecycleCancel := context.WithCancel(context.Background())
	peer := &previewFixture{
		ready: make(chan struct{}), lifecycleCtx: lifecycleCtx, lifecycleCancel: lifecycleCancel,
	}
	peer.innerConn = &previewV2Conn{p: peer}
	peer.inner = newPreviewMockAgent(model, peer.innerConn)
	peer.conn = acp.NewConnection(peer.handle, stdout, stdin)
	close(peer.ready)
	go func() {
		<-peer.conn.Done()
		lifecycleCancel()
	}()
	<-peer.conn.Done()
	lifecycleCancel()
}

func (p *previewFixture) handle(ctx context.Context, method string, raw json.RawMessage) (any, *acp.RequestError) {
	<-p.ready
	p.mu.Lock()
	defer p.mu.Unlock()
	switch method {
	case "initialize":
		return p.initialize(ctx, raw)
	case "session/new":
		return p.newSession(ctx, raw)
	case "session/resume":
		return p.resume(ctx, raw)
	case "session/prompt":
		return p.prompt(ctx, raw)
	case "session/set_config_option":
		return p.setConfigOption(ctx, raw)
	case "session/cancel":
		var note wire.CancelSessionNotification
		if json.Unmarshal(raw, &note) != nil || note.SessionID != p.session {
			return nil, nil
		}
		traceACP("session_cancel", string(p.session), nil)
		if !p.busy {
			return nil, nil
		}
		if p.activeInner {
			_ = p.inner.Cancel(ctx, acp.CancelNotification{SessionId: acp.SessionId(p.session)})
			return nil, nil
		}
		p.busy = false
		return nil, p.state(ctx, wire.StateIdle, wire.StopReasonCancelled)
	case "terminal/cancel":
		var req wire.CancelTerminalRequest
		if json.Unmarshal(raw, &req) != nil || req.SessionID != p.session || req.TerminalID == "" {
			return nil, acp.NewInvalidParams(nil)
		}
		if !p.cancellableTerminals[req.TerminalID] {
			return nil, acp.NewInvalidParams("terminal is not cancellable")
		}
		p.cancellableTerminals[req.TerminalID] = false
		traceACP("terminal_cancel", string(p.session), map[string]string{
			"terminal_id": string(req.TerminalID),
		})
		return wire.CancelTerminalResponse{}, nil
	case "session/close":
		var req wire.CloseSessionRequest
		if json.Unmarshal(raw, &req) == nil && req.SessionID != "" {
			_, _ = p.inner.CloseSession(ctx, acp.CloseSessionRequest{SessionId: acp.SessionId(req.SessionID)})
		}
		return wire.CloseSessionResponse{}, nil
	default:
		return nil, acp.NewMethodNotFound(method)
	}
}

func (p *previewFixture) initialize(ctx context.Context, raw json.RawMessage) (any, *acp.RequestError) {
	if !mockACPV2Enabled() {
		return legacyACPInitializeResponse(), nil
	}
	var req wire.InitializeRequest
	_ = json.Unmarshal(raw, &req)
	traceACP("initialize", "", nil)
	if err := awaitPreviewInitializeFixture(ctx); err != nil {
		return wire.InitializeResponse{}, err
	}
	return previewInitializeResponse(req.Capabilities)
}

func awaitPreviewInitializeFixture(ctx context.Context) *acp.RequestError {
	if marker := os.Getenv("E2E_MOCK_AGENT_INITIALIZE_RELEASE_FILE"); marker != "" {
		if err := waitForScriptFile(ctx, marker); err != nil {
			return acp.NewInternalError(err.Error())
		}
	} else if delay := parseInitializeDelay(); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return acp.NewRequestCancelled(ctx.Err().Error())
		case <-timer.C:
		}
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_FAIL_INITIALIZE")), "true") {
		return acp.NewInternalError("mock ACP initialization failed by E2E fixture")
	}
	return nil
}

func previewInitializeDetails(caps *wire.ClientCapabilities) (wire.Implementation, map[string]any, map[string]any) {
	info := wire.Implementation{Name: "mock-agent", Version: "2.0.0"}
	var meta map[string]any
	bridgeInfo := mockClaudeBridgeAgentInfo()
	if bridgeInfo != nil {
		info = wire.Implementation{Name: bridgeInfo.Name, Version: bridgeInfo.Version}
	}
	copilotFixture := copilotNativeFixtureEnabled() || copilotSkillBudgetFixtureEnabled()
	if copilotFixture {
		info = wire.Implementation{Name: "GitHub Copilot CLI", Version: "1.0.123"}
	} else {
		meta = mockClaudeCodeMeta()
	}
	var goalMeta map[string]any
	if !copilotFixture && bridgeInfo == nil && previewRequestsAirGoals(caps) {
		info = wire.Implementation{Name: "mock-agent", Version: "1.0.0"}
		goalMeta = airGoalMeta(map[string]any{"version": 1, "controlMethod": "_session/goal", "actions": []string{"set", "clear"}})
	}
	return info, meta, goalMeta
}

func previewInitializeResponse(caps *wire.ClientCapabilities) (any, *acp.RequestError) {
	info, meta, goalMeta := previewInitializeDetails(caps)
	capabilities := &wire.AgentCapabilities{Session: &wire.SessionCapabilities{
		Prompt: &wire.PromptCapabilities{Image: &wire.Capability{}},
		MCP:    &wire.MCPCapabilities{HTTP: &wire.Capability{}},
	}}
	if meta != nil {
		encoded, err := json.Marshal(meta)
		if err != nil {
			return wire.InitializeResponse{}, acp.NewInternalError(err.Error())
		}
		capabilities.Meta = encoded
	}
	response := wire.InitializeResponse{ProtocolVersion: 2, Info: info, Capabilities: capabilities}
	if goalMeta != nil {
		encoded, err := json.Marshal(goalMeta)
		if err != nil {
			return wire.InitializeResponse{}, acp.NewInternalError(err.Error())
		}
		response.Meta = encoded
	}
	return response, nil
}

func previewRequestsAirGoals(caps *wire.ClientCapabilities) bool {
	if caps == nil || len(caps.Meta) == 0 {
		return false
	}
	var meta map[string]any
	if json.Unmarshal(caps.Meta, &meta) != nil {
		return false
	}
	return requestsAirGoals(meta)
}

func (p *previewFixture) setConfigOption(
	ctx context.Context, raw json.RawMessage,
) (wire.SetSessionConfigOptionResponse, *acp.RequestError) {
	var req wire.SetSessionConfigOptionRequest
	if json.Unmarshal(raw, &req) != nil || req.SessionID != p.session {
		return wire.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(nil)
	}
	selected, ok := req.Value.(wire.SelectConfigValue)
	if !ok {
		return wire.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(nil)
	}
	response, err := p.inner.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{
		ValueId: &acp.SetSessionConfigOptionValueId{
			SessionId: acp.SessionId(req.SessionID),
			ConfigId:  acp.SessionConfigId(req.ConfigID),
			Value:     acp.SessionConfigValueId(selected),
		},
	})
	if err != nil {
		return wire.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(nil)
	}
	options, err := convertPreviewConfigOptions(response.ConfigOptions)
	if err != nil {
		return wire.SetSessionConfigOptionResponse{}, acp.NewInternalError(nil)
	}
	return wire.SetSessionConfigOptionResponse{ConfigOptions: options}, nil
}

func (p *previewFixture) newSession(ctx context.Context, raw json.RawMessage) (wire.NewSessionResponse, *acp.RequestError) {
	var req wire.NewSessionRequest
	if json.Unmarshal(raw, &req) != nil || !filepath.IsAbs(req.Cwd) {
		return wire.NewSessionResponse{}, acp.NewInvalidParams(nil)
	}
	p.session, p.history = wire.SessionID(uuid.NewString()), nil
	p.busy, p.activeInner = false, false
	p.cancellableTerminals = nil
	p.path = previewHistoryPath(p.session)
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return wire.NewSessionResponse{}, acp.NewInternalError(nil)
	}
	if err := p.saveHistory(); err != nil {
		return wire.NewSessionResponse{}, err
	}
	options, err := p.registerInnerSession(p.session, req.MCPServers)
	if err != nil {
		return wire.NewSessionResponse{}, acp.NewInternalError(nil)
	}
	traceACP("session_new", string(p.session), nil)
	if noticeErr := p.inner.emitSessionNoticeFixture(ctx, acp.SessionId(p.session)); noticeErr != nil {
		return wire.NewSessionResponse{}, acp.NewInternalError(nil)
	}
	go p.inner.emitAvailableCommandsAfterDelay(acp.SessionId(p.session))
	return wire.NewSessionResponse{SessionID: p.session, ConfigOptions: options}, nil
}

func (p *previewFixture) resume(ctx context.Context, raw json.RawMessage) (wire.ResumeSessionResponse, *acp.RequestError) {
	var req wire.ResumeSessionRequest
	if json.Unmarshal(raw, &req) != nil || !filepath.IsAbs(req.Cwd) || uuid.Validate(string(req.SessionID)) != nil ||
		req.ReplayFrom == nil || req.ReplayFrom.Type != "start" {
		return wire.ResumeSessionResponse{}, acp.NewInvalidParams(nil)
	}
	path := previewHistoryPath(req.SessionID)
	content, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(content, &p.history) != nil {
		return wire.ResumeSessionResponse{}, acp.NewInvalidParams(nil)
	}
	p.session, p.path = req.SessionID, path
	p.busy, p.activeInner = false, false
	p.cancellableTerminals = nil
	traceACP("session_load", string(p.session), nil)
	traceACP("resume", string(p.session), nil)
	if err := mockContinuationRestoreFailure(acp.SessionId(p.session)); err != nil {
		return wire.ResumeSessionResponse{}, acp.NewInternalError(err.Error())
	}
	if parseFailOnResumeFlag() {
		_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: refusing resume for session %s (--fail-on-resume), exiting 1\n", os.Getpid(), p.session)
		os.Exit(1)
	}
	if delay := parseResumeDelayFlag(); delay > 0 {
		_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: delaying resume for session %s by %s\n", os.Getpid(), p.session, delay)
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return wire.ResumeSessionResponse{}, acp.NewRequestCancelled(ctx.Err().Error())
		}
	}
	options, err := p.registerInnerSession(p.session, req.MCPServers)
	if err != nil {
		return wire.ResumeSessionResponse{}, acp.NewInternalError(nil)
	}
	p.inner.mu.Lock()
	p.inner.startupModelWarningResumed[acp.SessionId(p.session)] = true
	delete(p.inner.commandsEmitted, acp.SessionId(p.session))
	p.inner.mu.Unlock()
	for _, entry := range p.history {
		if err := p.answer(ctx, entry); err != nil {
			return wire.ResumeSessionResponse{}, err
		}
	}
	if err := p.update(ctx, wire.ReplayComplete{}); err != nil {
		return wire.ResumeSessionResponse{}, err
	}
	if mockMCPStartupReportEnabled() {
		if err := p.inner.emitMCPStartupReport(ctx, acp.SessionId(p.session)); err != nil {
			return wire.ResumeSessionResponse{}, acp.NewInternalError(err.Error())
		}
	}
	go p.inner.emitAvailableCommandsAfterDelay(acp.SessionId(p.session))
	if err := p.inner.emitCopilotInterruptionReplay(ctx, acp.SessionId(p.session)); err != nil {
		return wire.ResumeSessionResponse{}, acp.NewInternalError(err.Error())
	}
	return wire.ResumeSessionResponse{ConfigOptions: options}, nil
}

func previewPromptText(blocks []wire.ContentBlock) string {
	var text strings.Builder
	for _, block := range blocks {
		if block.Text != nil {
			text.WriteString(*block.Text)
		}
	}
	return text.String()
}

func (p *previewFixture) prompt(ctx context.Context, raw json.RawMessage) (wire.PromptResponse, *acp.RequestError) {
	var req wire.PromptRequest
	if json.Unmarshal(raw, &req) != nil || req.SessionID != p.session || p.busy {
		return wire.PromptResponse{}, acp.NewInvalidParams(nil)
	}
	promptText := previewPromptText(req.Prompt)
	if lines := previewScriptLines(promptText); len(lines) > 0 {
		return p.promptDelegated(ctx, p.session, req)
	}
	if strings.Contains(promptText, "/e2e:acp-v2-") ||
		strings.Contains(promptText, "/claude-notification-recovery") ||
		strings.Contains(promptText, "/claude-wake-") ||
		strings.Contains(promptText, "/e2e:codex-policy-warning") ||
		strings.Contains(promptText, "/e2e:claude-shell-identity") ||
		strings.Contains(promptText, "/e2e:claude-idle-compaction") {
		return p.promptPinnedV2(ctx, promptText)
	}
	return p.promptDelegated(ctx, p.session, req)
}

// promptPinnedV2 handles prompts whose exact ACP v2 wire behavior is asserted by
// the ACP v2 preview and notification recovery fixtures.
func (p *previewFixture) promptPinnedV2(
	ctx context.Context, promptText string,
) (wire.PromptResponse, *acp.RequestError) {
	traceACP("prompt", string(p.session), map[string]string{"prompt": promptText})
	if strings.Contains(promptText, "/claude-notification-recovery") {
		return p.promptClaudeNotificationRecovery(ctx)
	}
	if strings.Contains(promptText, "/claude-wake-") {
		return p.promptClaudeWake(ctx, promptText)
	}
	if strings.Contains(promptText, "/e2e:codex-policy-warning") {
		return p.promptPolicyWarning(ctx, strings.Contains(promptText, "-mismatch"))
	}
	if strings.Contains(promptText, "/e2e:claude-shell-identity") {
		return p.promptShellIdentity(ctx)
	}
	if strings.Contains(promptText, "/e2e:claude-idle-compaction") {
		return p.promptIdleCompaction(ctx)
	}
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: "ACP v2 completed response"}
	if strings.Contains(promptText, "/e2e:acp-v2-hold") {
		p.busy = true
		entry.Text = "ACP v2 response before cancellation"
	}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.answer(ctx, entry); err != nil {
		return wire.PromptResponse{}, err
	}
	if !p.busy {
		if err := p.state(ctx, wire.StateIdle, wire.StopReasonEndTurn); err != nil {
			return wire.PromptResponse{}, err
		}
	}
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) promptClaudeNotificationRecovery(ctx context.Context) (wire.PromptResponse, *acp.RequestError) {
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: "Detached shell is running in the background."}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	terminalID := wire.TerminalID("notification-terminal")
	callID := wire.ToolCallID("notification-shell-launch")
	initialOutput := base64.StdEncoding.EncodeToString([]byte("Mock notification shell output\n"))
	if err := p.update(ctx, wire.TerminalUpdate{
		TerminalID: terminalID, Command: acp.OptionalValue("go test ./..."),
		Output: acp.OptionalValue(wire.TerminalOutput{Data: initialOutput}),
	}); err != nil {
		return wire.PromptResponse{}, err
	}
	content, err := json.Marshal([]wire.ToolCallContent{{Type: "terminal", TerminalID: &terminalID}})
	if err != nil {
		return wire.PromptResponse{}, acp.NewInternalError(nil)
	}
	var contentPatch acp.Optional[[]wire.ToolCallContent]
	if json.Unmarshal(content, &contentPatch) != nil {
		return wire.PromptResponse{}, acp.NewInternalError(nil)
	}
	if err := p.update(ctx, wire.ToolCallUpdate{
		ToolCallID: callID, Title: acp.OptionalValue("Run notification check"),
		Status: acp.OptionalValue("completed"), Content: contentPatch,
	}); err != nil {
		return wire.PromptResponse{}, err
	}
	background := acp.OptionalValue([]wire.BackgroundWork{{Type: "terminal", TerminalID: &terminalID}})
	if err := p.update(ctx, wire.StateUpdate{State: wire.StateRunning, Background: background}); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.answer(ctx, entry); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.update(ctx, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn), Background: background,
	}); err != nil {
		return wire.PromptResponse{}, err
	}
	session := p.session
	signalPath := strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_CLAUDE_NOTIFICATION_RELEASE_FILE"))
	go p.releaseClaudeNotificationRecovery(session, terminalID, background, signalPath)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) releaseClaudeNotificationRecovery(
	session wire.SessionID, terminalID wire.TerminalID,
	background acp.Optional[[]wire.BackgroundWork], signalPath string,
) {
	time.Sleep(250 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	finalOutput := base64.StdEncoding.EncodeToString([]byte("Mock notification shell finished\n"))
	if err := p.sendUpdate(ctx, session, wire.TerminalUpdate{
		TerminalID: terminalID, Command: acp.OptionalValue("go test ./..."),
		Output:     acp.OptionalValue(wire.TerminalOutput{Data: finalOutput}),
		ExitStatus: acp.OptionalValue(wire.TerminalExitStatus{}),
	}); err != nil {
		return
	}
	if err := p.sendUpdate(ctx, session, wire.MessageChunk{
		Kind: wire.UpdateAgentMessageChunk, MessageID: "notification-followup-start",
		Content: wire.TextBlock("Background follow-up started."),
	}); err != nil {
		return
	}
	if err := p.sendUpdate(ctx, session, wire.ToolCallUpdate{
		ToolCallID: "notification-denied-bash", Name: acp.OptionalValue("Bash"),
		Title: acp.OptionalValue("Run denied command"), Kind: acp.OptionalValue("execute"),
		Status: acp.OptionalValue("failed"),
	}); err != nil {
		return
	}
	if signalPath != "" {
		deadline := time.Now().Add(2 * time.Minute)
		for time.Now().Before(deadline) {
			if raw, readErr := os.ReadFile(signalPath); readErr == nil &&
				strings.TrimSpace(string(raw)) == "release-follow-up" {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	} else {
		time.Sleep(250 * time.Millisecond)
	}
	if err := p.sendUpdate(ctx, session, wire.MessageChunk{
		Kind: wire.UpdateAgentMessageChunk, MessageID: "notification-followup-final",
		Content: wire.TextBlock("Background follow-up final reply."),
	}); err != nil {
		return
	}
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn), Background: background,
	})
}

const previewCodexPolicyNotice = "This content was flagged for possible cybersecurity risk. If this seems wrong, try rephrasing your request. If you’re doing authorized security work that requires more cyber permissive safeguards, apply for Daybreak access via https://platform.openai.com/settings/organization/status-and-access before retrying."

func (p *previewFixture) promptPolicyWarning(ctx context.Context, mismatch bool) (wire.PromptResponse, *acp.RequestError) {
	text := previewCodexPolicyNotice
	if mismatch {
		text = strings.Replace(text, "status-and-access", "status-and-access-variant", 1)
	}
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: text}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.answer(ctx, entry); err != nil {
		return wire.PromptResponse{}, err
	}
	update := wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonError),
		Error: &wire.StateError{Code: -32603, Message: "provider policy failure"},
	}
	if err := p.update(ctx, update); err != nil {
		return wire.PromptResponse{}, err
	}
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) promptShellIdentity(ctx context.Context) (wire.PromptResponse, *acp.RequestError) {
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: "Detached shell identity launched."}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.answer(ctx, entry); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateIdle, wire.StopReasonEndTurn); err != nil {
		return wire.PromptResponse{}, err
	}
	terminalID := wire.TerminalID("shell-launch")
	callID := wire.ToolCallID("shell-launch")
	rawInput := json.RawMessage(`{"command":"go test ./...","description":"Run detached identity check","run_in_background":true}`)
	if p.cancellableTerminals == nil {
		p.cancellableTerminals = make(map[wire.TerminalID]bool)
	}
	p.cancellableTerminals[terminalID] = true
	session := p.session
	signalPath := strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_CLAUDE_SHELL_IDENTITY_SIGNAL_FILE"))
	go p.launchShellIdentityNotification(session, signalPath, callID, terminalID, rawInput)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

// launchShellIdentityNotification starts a turn the agent chooses itself after
// the prompt turn ends. The detached shell launch belongs to that import-free
// notification turn while the job outlives it.
func (p *previewFixture) launchShellIdentityNotification(
	session wire.SessionID,
	signalPath string,
	callID wire.ToolCallID,
	terminalID wire.TerminalID,
	rawInput json.RawMessage,
) {
	time.Sleep(150 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	initialOutput := base64.StdEncoding.EncodeToString([]byte("Mock shell identity output\n"))
	content, err := json.Marshal([]wire.ToolCallContent{{Type: "terminal", TerminalID: &terminalID}})
	if err != nil {
		return
	}
	var contentPatch acp.Optional[[]wire.ToolCallContent]
	if json.Unmarshal(content, &contentPatch) != nil {
		return
	}
	background := acp.OptionalValue([]wire.BackgroundWork{{Type: "terminal", TerminalID: &terminalID}})
	updates := []wire.SessionUpdateValue{
		wire.StateUpdate{State: wire.StateRunning},
		wire.MessageChunk{
			Kind: wire.UpdateAgentMessageChunk, MessageID: "shell-identity-notification",
			Content: wire.TextBlock("Starting detached identity check."),
		},
		wire.ToolCallUpdate{
			ToolCallID: callID, Name: acp.OptionalValue("Bash"),
			Title: acp.OptionalValue("Run detached identity check"),
			Kind:  acp.OptionalValue("execute"), Status: acp.OptionalValue("pending"),
			RawInput: acp.OptionalValue(rawInput),
		},
		wire.TerminalUpdate{
			TerminalID: terminalID, Command: acp.OptionalValue("go test ./..."),
			Output:       acp.OptionalValue(wire.TerminalOutput{Data: initialOutput}),
			Capabilities: acp.OptionalValue(wire.TerminalCapabilities{Cancel: &wire.Capability{}}),
		},
		wire.ToolCallUpdate{
			ToolCallID: callID, Title: acp.OptionalValue("Run detached identity check"),
			Status: acp.OptionalValue("completed"), Content: contentPatch,
		},
		wire.StateUpdate{State: wire.StateRunning, Background: background},
		wire.StateUpdate{
			State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn), Background: background,
		},
	}
	for _, update := range updates {
		if p.sendUpdate(ctx, session, update) != nil {
			return
		}
	}
	go p.releaseShellIdentity(signalPath, session, callID, terminalID, rawInput)
}

func (p *previewFixture) releaseShellIdentity(
	signalPath string,
	session wire.SessionID,
	callID wire.ToolCallID,
	terminalID wire.TerminalID,
	rawInput json.RawMessage,
) {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		if signalPath != "" {
			if raw, err := os.ReadFile(signalPath); err == nil &&
				strings.TrimSpace(string(raw)) == "release-terminal-frames" {
				break
			}
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	p.mu.Lock()
	if p.cancellableTerminals != nil {
		delete(p.cancellableTerminals, terminalID)
	}
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	finalOutput := base64.StdEncoding.EncodeToString([]byte("Mock shell identity output\nfinished\n"))
	updates := []wire.SessionUpdateValue{
		wire.TerminalUpdate{
			TerminalID: terminalID, Command: acp.OptionalValue("go test ./..."),
			Output:       acp.OptionalValue(wire.TerminalOutput{Data: finalOutput}),
			ExitStatus:   acp.OptionalValue(wire.TerminalExitStatus{}),
			Capabilities: acp.OptionalNull[wire.TerminalCapabilities](),
		},
		wire.ToolCallUpdate{
			ToolCallID: callID, Name: acp.OptionalValue("Bash"),
			Title: acp.OptionalValue("Run detached identity check"),
			Kind:  acp.OptionalValue("execute"), Status: acp.OptionalValue("completed"),
			RawInput: acp.OptionalValue(rawInput),
		},
	}
	for _, update := range updates {
		_ = p.sendUpdate(ctx, session, update)
	}
}

func (p *previewFixture) promptIdleCompaction(ctx context.Context) (wire.PromptResponse, *acp.RequestError) {
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: "Idle compaction fixture ready."}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.answer(ctx, entry); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateIdle, wire.StopReasonEndTurn); err != nil {
		return wire.PromptResponse{}, err
	}
	session := p.session
	releasePath := strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_CLAUDE_NOTIFICATION_RELEASE_FILE"))
	go p.runIdleCompactionCycle(session, releasePath)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) runIdleCompactionCycle(session wire.SessionID, releasePath string) {
	time.Sleep(150 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if p.sendUpdate(ctx, session, wire.StateUpdate{State: wire.StateRunning}) != nil {
		return
	}
	compactionID := wire.CompactionID("idle-compaction")
	if p.sendUpdate(ctx, session, wire.CompactionUpdate{
		CompactionID: compactionID, Status: acp.OptionalValue("in_progress"),
	}) != nil {
		return
	}
	deadline := time.Now().Add(2 * time.Minute)
	for {
		if releasePath != "" {
			if raw, err := os.ReadFile(releasePath); err == nil &&
				strings.TrimSpace(string(raw)) == "release-compaction" {
				break
			}
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	if p.sendUpdate(ctx, session, wire.CompactionUpdate{
		CompactionID: compactionID, Status: acp.OptionalValue("completed"),
	}) != nil {
		return
	}
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn),
	})
}

func (p *previewFixture) sendUpdate(ctx context.Context, session wire.SessionID, update wire.SessionUpdateValue) *acp.RequestError {
	p.ioMu.Lock()
	defer p.ioMu.Unlock()
	err := p.conn.SendNotification(ctx, "session/update", wire.UpdateSessionNotification{
		SessionID: session, Update: wire.SessionUpdate{Value: update},
	})
	if err != nil {
		return acp.NewInternalError(nil)
	}
	return nil
}

func (p *previewFixture) saveHistory() *acp.RequestError {
	content, err := json.Marshal(p.history)
	if err != nil || os.WriteFile(p.path, content, 0o600) != nil {
		return acp.NewInternalError(nil)
	}
	return nil
}

func (p *previewFixture) answer(ctx context.Context, entry previewHistoryEntry) *acp.RequestError {
	return p.update(ctx, wire.MessageChunk{Kind: wire.UpdateAgentMessageChunk, MessageID: wire.MessageID(entry.ID), Content: wire.TextBlock(entry.Text)})
}

func (p *previewFixture) state(ctx context.Context, state wire.SessionState, reason wire.StopReason) *acp.RequestError {
	return p.sendStateWithError(ctx, p.session, state, reason, nil)
}

func (p *previewFixture) sendStateWithError(
	ctx context.Context,
	session wire.SessionID,
	state wire.SessionState,
	reason wire.StopReason,
	stateErr *wire.StateError,
) *acp.RequestError {
	update := wire.StateUpdate{State: state, Error: stateErr}
	if reason != "" {
		update.StopReason = acp.OptionalValue(reason)
	}
	return p.sendUpdate(ctx, session, update)
}

func (p *previewFixture) update(ctx context.Context, update wire.SessionUpdateValue) *acp.RequestError {
	return p.sendUpdate(ctx, p.session, update)
}
