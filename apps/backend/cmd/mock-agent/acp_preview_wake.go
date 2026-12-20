package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/google/uuid"
)

const (
	previewWakeParentReply = "Background wake job is running."
	wakeOutcomeInvalid     = "invalid"
)

// promptClaudeWake models a background job finishing after its parent prompt
// settled. The selected wake path waits for real client replies before it emits
// any outcome, so the browser journey proves permission and question routing
// rather than adapter-internal shortcuts.
func (p *previewFixture) promptClaudeWake(ctx context.Context, promptText string) (wire.PromptResponse, *acp.RequestError) {
	mode := "requests"
	switch {
	case strings.Contains(promptText, "/claude-wake-queue"):
		mode = "queue"
	case strings.Contains(promptText, "/claude-wake-expire"):
		mode = "expire"
	}
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: previewWakeParentReply}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	terminalID := wire.TerminalID("wake-terminal")
	callID := wire.ToolCallID("wake-shell-launch")
	initialOutput := base64.StdEncoding.EncodeToString([]byte("Mock wake shell output\n"))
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
		ToolCallID: callID, Title: acp.OptionalValue("Run wake check"),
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
	go p.runClaudeWake(session, mode, terminalID, background, signalPath)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) runClaudeWake(
	session wire.SessionID,
	mode string,
	terminalID wire.TerminalID,
	background acp.Optional[[]wire.BackgroundWork],
	signalPath string,
) {
	if signalPath != "" {
		if !waitWakeSignal(signalPath, "release-follow-up", 2*time.Minute) {
			return
		}
	} else {
		time.Sleep(250 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	finalOutput := base64.StdEncoding.EncodeToString([]byte("Mock wake shell finished\n"))
	_ = p.sendUpdate(ctx, session, wire.TerminalUpdate{
		TerminalID: terminalID, Command: acp.OptionalValue("go test ./..."),
		Output:     acp.OptionalValue(wire.TerminalOutput{Data: finalOutput}),
		ExitStatus: acp.OptionalValue(wire.TerminalExitStatus{}),
	})
	if err := p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateRequiresAction, Background: background,
	}); err != nil {
		return
	}
	switch mode {
	case "requests":
		p.runWakePermissionAndForm(ctx, session)
	case "queue":
		p.runWakePermissionReject(ctx, session)
	case "expire":
		p.runWakePermissionWithdraw(ctx, session, signalPath)
	default:
		p.runWakePermissionAndForm(ctx, session)
	}
}

func (p *previewFixture) runWakePermissionAndForm(ctx context.Context, session wire.SessionID) {
	permission := p.sendWakePermission(ctx, session, "requests")
	traceACP("wake_permission_response", string(session), map[string]string{"value": permission})
	form := p.sendWakeForm(ctx, session)
	traceACP("wake_form_response", string(session), map[string]string{"value": form})
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn),
	})
}

func (p *previewFixture) runWakePermissionReject(ctx context.Context, session wire.SessionID) {
	permission := p.sendWakePermission(ctx, session, "queue")
	traceACP("wake_permission_response", string(session), map[string]string{"value": permission})
	// Rejection carries no message or tool update. The qualifying idle boundary
	// alone settles the request-created turn and releases the queued follow-up.
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn),
	})
}

func (p *previewFixture) runWakePermissionWithdraw(
	ctx context.Context, session wire.SessionID, signalPath string,
) {
	requestCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan string, 1)
	go func() {
		traceACP("wake_permission_request", string(session), map[string]string{"value": "read"})
		params := wakePermissionParams(session)
		result, err := acp.SendRequest[json.RawMessage](p.conn, requestCtx, "session/request_permission", params)
		if err != nil {
			done <- "withdrawn"
			return
		}
		done <- wakePermissionOutcome(result)
	}()
	withdrawPath := signalPath + ".withdraw"
	if signalPath != "" {
		if !waitWakeSignal(withdrawPath, "withdraw-permission", 2*time.Minute) {
			return
		}
	} else {
		time.Sleep(500 * time.Millisecond)
	}
	cancel()
	outcome := <-done
	traceACP("wake_permission_response", string(session), map[string]string{"value": outcome})
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn),
	})
}

func wakePermissionParams(session wire.SessionID) map[string]any {
	return map[string]any{
		"sessionId": string(session),
		"title":     "Read background log",
		"subject": map[string]any{
			"type": "tool_call",
			"toolCall": map[string]any{
				"toolCallId": "wake-read-tool",
				"name":       "Read",
			},
		},
		"options": []map[string]any{
			{"optionId": "allow", "name": "Approve", "kind": "allow_once"},
			{"optionId": "reject", "name": "Reject", "kind": "reject_once"},
		},
	}
}

func (p *previewFixture) sendWakePermission(ctx context.Context, session wire.SessionID, mode string) string {
	traceACP("wake_permission_request", string(session), map[string]string{"value": mode})
	result, err := acp.SendRequest[json.RawMessage](p.conn, ctx, "session/request_permission", wakePermissionParams(session))
	if err != nil {
		return "error"
	}
	return wakePermissionOutcome(result)
}

func wakePermissionOutcome(raw json.RawMessage) string {
	var response struct {
		Outcome struct {
			Outcome  string `json:"outcome"`
			OptionID string `json:"optionId"`
		} `json:"outcome"`
	}
	if json.Unmarshal(raw, &response) != nil {
		return wakeOutcomeInvalid
	}
	if response.Outcome.Outcome == "selected" {
		return "selected:" + response.Outcome.OptionID
	}
	if response.Outcome.Outcome == "" {
		return wakeOutcomeInvalid
	}
	return response.Outcome.Outcome
}

func (p *previewFixture) sendWakeForm(ctx context.Context, session wire.SessionID) string {
	traceACP("wake_form_request", string(session), map[string]string{"value": "continue"})
	params := map[string]any{
		"sessionId": string(session),
		"mode":      "form",
		"message":   "Continue after reading the log?",
		"requestedSchema": json.RawMessage(`{
			"type":"object",
			"properties":{
				"choice":{
					"type":"string",
					"title":"Continue reading?",
					"description":"Choose whether to continue after reading the background log.",
					"enum":["yes","no"]
				}
			},
			"required":["choice"]
		}`),
	}
	result, err := acp.SendRequest[json.RawMessage](p.conn, ctx, "elicitation/create", params)
	if err != nil {
		return "error"
	}
	var response wire.CreateElicitationResponse
	if json.Unmarshal(result, &response) != nil {
		return wakeOutcomeInvalid
	}
	value := string(response.Action)
	if raw, ok := response.Content["choice"]; ok {
		var choice string
		if json.Unmarshal(raw, &choice) == nil && choice != "" {
			value += ":" + choice
		}
	}
	return value
}

func waitWakeSignal(path, want string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if raw, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(raw)) == want {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}
