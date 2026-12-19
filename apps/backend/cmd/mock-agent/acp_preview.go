package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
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

const previewHistoryDirectory = ".kandev/mock-acp-v2"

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
	conn    *acp.Connection
	ready   chan struct{}
	mu      sync.Mutex
	ioMu    sync.Mutex
	session wire.SessionID
	path    string
	history []previewHistoryEntry
	busy    bool
}

func runACPPreviewFixture(stdin io.Reader, stdout io.Writer) {
	peer := &previewFixture{ready: make(chan struct{})}
	peer.conn = acp.NewConnection(peer.handle, stdout, stdin)
	close(peer.ready)
	<-peer.conn.Done()
}

func (p *previewFixture) handle(ctx context.Context, method string, raw json.RawMessage) (any, *acp.RequestError) {
	<-p.ready
	p.mu.Lock()
	defer p.mu.Unlock()
	switch method {
	case "initialize":
		traceACP("initialize_v2", "", nil)
		return wire.InitializeResponse{
			ProtocolVersion: 2, Info: wire.Implementation{Name: "mock-agent", Version: "2.0.0"},
			Capabilities: &wire.AgentCapabilities{Session: &wire.SessionCapabilities{
				MCP: &wire.MCPCapabilities{HTTP: &wire.Capability{}},
			}},
		}, nil
	case "session/new":
		return p.newSession(raw)
	case "session/resume":
		return p.resume(ctx, raw)
	case "session/prompt":
		return p.prompt(ctx, raw)
	case "session/set_config_option":
		return p.setConfigOption(raw)
	case "session/cancel":
		var note wire.CancelSessionNotification
		if json.Unmarshal(raw, &note) != nil || note.SessionID != p.session {
			return nil, nil
		}
		traceACP("session_cancel", string(p.session), nil)
		if !p.busy {
			return nil, nil
		}
		p.busy = false
		return nil, p.state(ctx, wire.StateIdle, wire.StopReasonCancelled)
	case "session/close":
		return wire.CloseSessionResponse{}, nil
	default:
		return nil, acp.NewMethodNotFound(method)
	}
}

func (p *previewFixture) setConfigOption(raw json.RawMessage) (wire.SetSessionConfigOptionResponse, *acp.RequestError) {
	var req wire.SetSessionConfigOptionRequest
	if json.Unmarshal(raw, &req) != nil || req.SessionID != p.session {
		return wire.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(nil)
	}
	options := previewFixtureConfig()
	for _, option := range options {
		if req.ConfigID == option.ConfigID && req.Value == wire.SelectConfigValue(option.Select.CurrentValue) {
			return wire.SetSessionConfigOptionResponse{ConfigOptions: options}, nil
		}
	}
	return wire.SetSessionConfigOptionResponse{}, acp.NewInvalidParams(nil)
}

func (p *previewFixture) newSession(raw json.RawMessage) (wire.NewSessionResponse, *acp.RequestError) {
	var req wire.NewSessionRequest
	if json.Unmarshal(raw, &req) != nil || !filepath.IsAbs(req.Cwd) {
		return wire.NewSessionResponse{}, acp.NewInvalidParams(nil)
	}
	p.session, p.history = wire.SessionID(uuid.NewString()), nil
	p.path = filepath.Join(req.Cwd, previewHistoryDirectory, string(p.session)+".json")
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return wire.NewSessionResponse{}, acp.NewInternalError(nil)
	}
	if err := p.saveHistory(); err != nil {
		return wire.NewSessionResponse{}, err
	}
	traceACP("session_new_v2", string(p.session), nil)
	return wire.NewSessionResponse{SessionID: p.session, ConfigOptions: previewFixtureConfig()}, nil
}

func (p *previewFixture) resume(ctx context.Context, raw json.RawMessage) (wire.ResumeSessionResponse, *acp.RequestError) {
	var req wire.ResumeSessionRequest
	if json.Unmarshal(raw, &req) != nil || !filepath.IsAbs(req.Cwd) || uuid.Validate(string(req.SessionID)) != nil ||
		req.ReplayFrom == nil || req.ReplayFrom.Type != "start" {
		return wire.ResumeSessionResponse{}, acp.NewInvalidParams(nil)
	}
	path := filepath.Join(req.Cwd, previewHistoryDirectory, string(req.SessionID)+".json")
	content, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(content, &p.history) != nil {
		return wire.ResumeSessionResponse{}, acp.NewInvalidParams(nil)
	}
	p.session, p.path = req.SessionID, path
	traceACP("session_resume_v2", string(p.session), nil)
	for _, entry := range p.history {
		if err := p.answer(ctx, entry); err != nil {
			return wire.ResumeSessionResponse{}, err
		}
	}
	if err := p.update(ctx, wire.ReplayComplete{}); err != nil {
		return wire.ResumeSessionResponse{}, err
	}
	return wire.ResumeSessionResponse{ConfigOptions: previewFixtureConfig()}, nil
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
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: "ACP v2 completed response"}
	if strings.Contains(promptText, "/e2e:simple-message") {
		entry.Text = "This is a simple mock response for e2e testing."
	}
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
	terminalID := wire.TerminalID("term-1")
	callID := wire.ToolCallID("shell-launch")
	initialOutput := base64.StdEncoding.EncodeToString([]byte("Mock shell identity output\n"))
	rawInput := json.RawMessage(`{"command":"go test ./...","description":"Run detached identity check","run_in_background":true}`)
	if err := p.update(ctx, wire.ToolCallUpdate{
		ToolCallID: callID, Name: acp.OptionalValue("Bash"), Title: acp.OptionalValue("Run detached identity check"),
		Kind: acp.OptionalValue("execute"), Status: acp.OptionalValue("pending"),
		RawInput: acp.OptionalValue(rawInput),
	}); err != nil {
		return wire.PromptResponse{}, err
	}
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
		ToolCallID: callID, Title: acp.OptionalValue("Run detached identity check"),
		Status: acp.OptionalValue("completed"), Content: contentPatch,
	}); err != nil {
		return wire.PromptResponse{}, err
	}
	background := acp.OptionalValue([]wire.BackgroundWork{{Type: "terminal", TerminalID: &terminalID}})
	if err := p.update(ctx, wire.StateUpdate{State: wire.StateRunning, Background: background}); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.update(ctx, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn), Background: background,
	}); err != nil {
		return wire.PromptResponse{}, err
	}
	session := p.session
	signalPath := strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_CLAUDE_SHELL_IDENTITY_SIGNAL_FILE"))
	go p.releaseShellIdentity(signalPath, session, callID, terminalID, rawInput)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	finalOutput := base64.StdEncoding.EncodeToString([]byte("Mock shell identity output\nfinished\n"))
	updates := []wire.SessionUpdateValue{
		wire.TerminalUpdate{
			TerminalID: terminalID, Command: acp.OptionalValue("go test ./..."),
			Output:     acp.OptionalValue(wire.TerminalOutput{Data: finalOutput}),
			ExitStatus: acp.OptionalValue(wire.TerminalExitStatus{}),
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
	update := wire.StateUpdate{State: state}
	if reason != "" {
		update.StopReason = acp.OptionalValue(reason)
	}
	return p.update(ctx, update)
}

func (p *previewFixture) update(ctx context.Context, update wire.SessionUpdateValue) *acp.RequestError {
	return p.sendUpdate(ctx, p.session, update)
}

func previewFixtureConfig() []wire.SessionConfigOption {
	return []wire.SessionConfigOption{
		previewFixtureOption(modelConfigID, "Model", modelFast, "Mock Fast"),
		previewFixtureOption("mode", "Mode", mockDefaultMode, "Default"),
	}
}

func previewFixtureOption(category, name, value, label string) wire.SessionConfigOption {
	return wire.SessionConfigOption{
		Type: "select", ConfigID: wire.ConfigID(category), Name: name, Category: &category,
		Select: &wire.SessionConfigSelect{CurrentValue: value, Options: wire.ConfigSelectOptions{
			Choices: []wire.ConfigSelectOption{{Value: value, Name: label}},
		}},
	}
}
