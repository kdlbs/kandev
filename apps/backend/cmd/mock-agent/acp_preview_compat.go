package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/google/uuid"
)

// previewInnerPromptGrace lets immediate v1 prompt rejections return as their
// original JSON-RPC error before the ACP v2 prompt is acknowledged.
const previewInnerPromptGrace = 100 * time.Millisecond

type previewV2Conn struct {
	p         *previewFixture
	mu        sync.Mutex
	messageID wire.MessageID
	text      strings.Builder
}

type previewDelegatedResult struct {
	response acp.PromptResponse
	err      error
}

func newPreviewMockAgent(model string, conn *previewV2Conn) *mockAgent {
	return &mockAgent{
		conn:                           conn,
		model:                          model,
		clientSupportsCompaction:       true,
		clientSupportsSessionNotices:   true,
		sessions:                       make(map[acp.SessionId]bool),
		promptCancels:                  make(map[acp.SessionId]context.CancelFunc),
		promptCancelHolds:              make(map[acp.SessionId]chan struct{}),
		detachedWork:                   make(map[acp.SessionId]map[*mockDetachedWork]struct{}),
		sessionMCPServers:              make(map[acp.SessionId]map[string]mcpServerDef),
		sessionConfig:                  make(map[acp.SessionId][]acp.SessionConfigOption),
		sessionModes:                   make(map[acp.SessionId]acp.SessionModeId),
		commandsEmitted:                make(map[acp.SessionId]bool),
		dynamicFallbackCounterSessions: make(map[acp.SessionId]acp.SessionId),
		promptSuggestionSessions:       make(map[acp.SessionId]bool),
		startupModelWarningEmitted:     make(map[acp.SessionId]bool),
		startupModelWarningResumed:     make(map[acp.SessionId]bool),
	}
}

func (c *previewV2Conn) beginTurn(messageID wire.MessageID) {
	c.mu.Lock()
	c.messageID = messageID
	c.text.Reset()
	c.mu.Unlock()
}

func (c *previewV2Conn) currentMessageID() wire.MessageID {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.messageID
}

func (c *previewV2Conn) finishTurnText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}

func (c *previewV2Conn) captureText(update acp.SessionUpdate) {
	if update.AgentMessageChunk == nil || update.AgentMessageChunk.Content.Text == nil {
		return
	}
	c.mu.Lock()
	c.text.WriteString(update.AgentMessageChunk.Content.Text.Text)
	c.mu.Unlock()
}

func (c *previewV2Conn) SessionUpdate(ctx context.Context, notification acp.SessionNotification) error {
	messageID := c.currentMessageID()
	value, err := convertPreviewSessionUpdate(notification.Update, messageID)
	if err != nil {
		return err
	}
	if value == nil {
		return nil
	}
	c.captureText(notification.Update)
	if sendErr := c.p.sendUpdate(ctx, wire.SessionID(notification.SessionId), value); sendErr != nil {
		return sendErr
	}
	return nil
}

func (c *previewV2Conn) RequestPermission(
	ctx context.Context,
	request acp.RequestPermissionRequest,
) (acp.RequestPermissionResponse, error) {
	options := make([]wire.PermissionOption, 0, len(request.Options))
	for _, option := range request.Options {
		options = append(options, wire.PermissionOption{
			OptionID: wire.PermissionOptionID(option.OptionId),
			Name:     option.Name,
			Kind:     wire.PermissionOptionKind(option.Kind),
		})
	}
	title := "Permission required"
	if request.ToolCall.Title != nil && strings.TrimSpace(*request.ToolCall.Title) != "" {
		title = *request.ToolCall.Title
	}
	wireRequest := wire.RequestPermissionRequest{
		SessionID: wire.SessionID(request.SessionId),
		Title:     title,
		Options:   options,
	}
	if request.ToolCall.ToolCallId != "" {
		tool := &wire.ToolCallUpdate{ToolCallID: wire.ToolCallID(request.ToolCall.ToolCallId)}
		if request.ToolCall.Title != nil {
			tool.Title = acp.OptionalValue(*request.ToolCall.Title)
		}
		if request.ToolCall.Kind != nil {
			tool.Kind = acp.OptionalValue(string(*request.ToolCall.Kind))
		}
		if request.ToolCall.Status != nil {
			tool.Status = acp.OptionalValue(string(*request.ToolCall.Status))
		}
		if raw, err := optionalPreviewRawJSON(request.ToolCall.RawInput); err == nil {
			tool.RawInput = raw
		}
		wireRequest.Subject = &wire.PermissionSubject{Type: "tool_call", ToolCall: tool}
	}
	response, err := acp.SendRequest[wire.RequestPermissionResponse](
		c.p.conn, ctx, wire.ClientMethodSessionRequestPermission, wireRequest,
	)
	if err != nil {
		return acp.RequestPermissionResponse{}, err
	}
	if response.Outcome.Outcome == "selected" && response.Outcome.OptionID != nil {
		return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{
			Selected: &acp.RequestPermissionOutcomeSelected{
				OptionId: acp.PermissionOptionId(*response.Outcome.OptionID),
				Outcome:  "selected",
			},
		}}, nil
	}
	return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{
		Cancelled: &acp.RequestPermissionOutcomeCancelled{Outcome: "cancelled"},
	}}, nil
}

func (c *previewV2Conn) Done() <-chan struct{} {
	if c.p != nil && c.p.lifecycleCtx != nil {
		return c.p.lifecycleCtx.Done()
	}
	closed := make(chan struct{})
	close(closed)
	return closed
}

func optionalPreviewRawJSON(value any) (acp.Optional[json.RawMessage], error) {
	if value == nil {
		return acp.Optional[json.RawMessage]{}, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return acp.Optional[json.RawMessage]{}, err
	}
	return acp.OptionalValue(json.RawMessage(raw)), nil
}

func convertPreviewSessionUpdate(
	update acp.SessionUpdate,
	fallbackMessageID wire.MessageID,
) (wire.SessionUpdateValue, error) {
	object, kind, err := previewUpdateEnvelope(update)
	if err != nil {
		return nil, err
	}
	if kind == "current_mode_update" {
		return nil, nil
	}
	if err := rewritePreviewUpdate(object, kind, fallbackMessageID); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return nil, err
	}
	var converted wire.SessionUpdate
	if err := json.Unmarshal(encoded, &converted); err != nil {
		return nil, fmt.Errorf("convert v1 %s update: %w", kind, err)
	}
	return converted.Value, nil
}

func previewUpdateEnvelope(
	update acp.SessionUpdate,
) (map[string]json.RawMessage, string, error) {
	raw, err := json.Marshal(update)
	if err != nil {
		return nil, "", err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, "", err
	}
	var kind string
	if err := json.Unmarshal(object["sessionUpdate"], &kind); err != nil {
		return nil, "", err
	}
	return object, kind, nil
}

func rewritePreviewUpdate(
	object map[string]json.RawMessage, kind string, fallbackMessageID wire.MessageID,
) error {
	switch kind {
	case "agent_message_chunk", "agent_thought_chunk", "user_message_chunk":
		if missingJSONField(object["messageId"]) {
			object["messageId"], _ = json.Marshal(string(fallbackMessageID))
		}
	case "tool_call":
		object["sessionUpdate"], _ = json.Marshal("tool_call_update")
	case "plan":
		rewritePreviewPlan(object)
	case "config_option_update":
		return rewritePreviewConfigOptions(object)
	case "available_commands_update":
		return rewritePreviewCommands(object)
	}
	return nil
}

func rewritePreviewPlan(object map[string]json.RawMessage) {
	entries := object["entries"]
	if len(entries) == 0 {
		entries = json.RawMessage("[]")
	}
	delete(object, "entries")
	object["sessionUpdate"], _ = json.Marshal("plan_update")
	object["plan"], _ = json.Marshal(map[string]any{
		"type": "items", "planId": "mock-agent-plan", "entries": entries,
	})
}

func rewritePreviewConfigOptions(object map[string]json.RawMessage) error {
	converted, err := convertPreviewConfigOptionsJSON(object["configOptions"])
	if err != nil {
		return err
	}
	object["configOptions"] = converted
	return nil
}

func rewritePreviewCommands(object map[string]json.RawMessage) error {
	converted, err := convertPreviewCommandsJSON(object["availableCommands"])
	if err != nil {
		return err
	}
	object["availableCommands"] = converted
	return nil
}

func missingJSONField(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "" || trimmed == "null"
}

func convertPreviewConfigOptions(options []acp.SessionConfigOption) ([]wire.SessionConfigOption, error) {
	raw, err := json.Marshal(options)
	if err != nil {
		return nil, err
	}
	converted, err := convertPreviewConfigOptionsJSON(raw)
	if err != nil {
		return nil, err
	}
	var result []wire.SessionConfigOption
	if err := json.Unmarshal(converted, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func convertPreviewConfigOptionsJSON(raw json.RawMessage) (json.RawMessage, error) {
	var options []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &options); err != nil {
		return nil, err
	}
	for _, option := range options {
		if id, ok := option["id"]; ok {
			if _, exists := option["configId"]; !exists {
				option["configId"] = id
			}
			delete(option, "id")
		}
		rawOptions, ok := option["options"]
		if !ok {
			continue
		}
		var items []map[string]json.RawMessage
		if err := json.Unmarshal(rawOptions, &items); err != nil {
			continue
		}
		for _, item := range items {
			if group, grouped := item["group"]; grouped {
				if _, exists := item["groupId"]; !exists {
					item["groupId"] = group
				}
				delete(item, "group")
			}
		}
		encoded, err := json.Marshal(items)
		if err != nil {
			return nil, err
		}
		option["options"] = encoded
	}
	return json.Marshal(options)
}

func convertPreviewCommandsJSON(raw json.RawMessage) (json.RawMessage, error) {
	var commands []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &commands); err != nil {
		return nil, err
	}
	for _, command := range commands {
		if _, exists := command["type"]; !exists {
			command["type"], _ = json.Marshal("command")
		}
		delete(command, "input")
	}
	return json.Marshal(commands)
}

func previewV1ContentBlocks(blocks []wire.ContentBlock) ([]acp.ContentBlock, error) {
	converted := make([]acp.ContentBlock, 0, len(blocks))
	for _, block := range blocks {
		raw, err := json.Marshal(block)
		if err != nil {
			return nil, err
		}
		var value acp.ContentBlock
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, err
		}
		converted = append(converted, value)
	}
	return converted, nil
}

func registerPreviewMCPServers(servers []wire.MCPServer) map[string]mcpServerDef {
	registered := make(map[string]mcpServerDef)
	for _, server := range servers {
		if server.HTTP != nil && server.HTTP.Name != "" && server.HTTP.URL != "" {
			registered[server.HTTP.Name] = mcpServerDef{URL: server.HTTP.URL, Type: "http"}
		}
	}
	mcpClientsMu.Lock()
	defer mcpClientsMu.Unlock()
	if mcpServers == nil {
		mcpServers = make(map[string]mcpServerDef)
	}
	for name, server := range registered {
		mcpServers[name] = server
		_, _ = fmt.Fprintf(logOutput, "mock-agent: registered ACP MCP server %s at %s\n", name, server.URL)
	}
	return registered
}

func (p *previewFixture) registerInnerSession(
	session wire.SessionID,
	servers []wire.MCPServer,
) ([]wire.SessionConfigOption, error) {
	defs := registerPreviewMCPServers(servers)
	sid := acp.SessionId(session)
	options := mockSessionConfigOptions()
	p.inner.mu.Lock()
	p.inner.sessions[sid] = true
	p.inner.sessionModes[sid] = mockDefaultMode
	p.inner.sessionConfig[sid] = options
	p.inner.sessionMCPServers[sid] = cloneMCPServerDefs(defs)
	p.inner.mu.Unlock()
	primeKandevMCPToolCatalog(context.Background())
	return convertPreviewConfigOptions(options)
}

func (p *previewFixture) promptDelegated(
	ctx context.Context,
	session wire.SessionID,
	req wire.PromptRequest,
) (wire.PromptResponse, *acp.RequestError) {
	blocks, err := previewV1ContentBlocks(req.Prompt)
	if err != nil {
		return wire.PromptResponse{}, acp.NewInvalidParams(nil)
	}
	entry := previewHistoryEntry{ID: uuid.NewString()}
	p.history = append(p.history, entry)
	if saveErr := p.saveHistory(); saveErr != nil {
		return wire.PromptResponse{}, saveErr
	}
	p.busy = true
	p.activeInner = true
	p.innerConn.beginTurn(wire.MessageID(entry.ID))
	if stateErr := p.state(ctx, wire.StateRunning, ""); stateErr != nil {
		p.busy, p.activeInner = false, false
		return wire.PromptResponse{}, stateErr
	}
	v1Request := acp.PromptRequest{SessionId: acp.SessionId(session), Prompt: blocks}
	runPrompt := func() previewDelegatedResult {
		response, promptErr := p.inner.Prompt(p.lifecycleCtx, v1Request)
		return previewDelegatedResult{response: response, err: promptErr}
	}
	// The prompt-error fixture tests request rejection. Its response must be
	// decided before acknowledging the prompt, regardless of goroutine scheduling.
	if _, _, isPromptError := parsePromptErrorCmd(extractPromptText(blocks)); isPromptError {
		return p.ackDelegatedTurn(ctx, session, entry.ID, runPrompt())
	}

	resultCh := make(chan previewDelegatedResult, 1)
	go func() { resultCh <- runPrompt() }()
	timer := time.NewTimer(previewInnerPromptGrace)
	defer timer.Stop()
	select {
	case result := <-resultCh:
		return p.ackDelegatedTurn(ctx, session, entry.ID, result)
	case <-timer.C:
		go p.finishDelegatedTurn(session, entry.ID, resultCh)
		return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
	}
}

func (p *previewFixture) ackDelegatedTurn(
	ctx context.Context,
	session wire.SessionID,
	entryID string,
	result previewDelegatedResult,
) (wire.PromptResponse, *acp.RequestError) {
	requestErr, state, reason, stateErr := p.completeDelegatedTurnLocked(entryID, result, false)
	if requestErr != nil {
		return wire.PromptResponse{}, requestErr
	}
	if state != "" {
		_ = p.sendStateWithError(ctx, session, state, reason, stateErr)
	}
	return wire.PromptResponse{MessageID: wire.MessageID(entryID + "-prompt")}, nil
}

func (p *previewFixture) finishDelegatedTurn(
	session wire.SessionID,
	entryID string,
	resultCh <-chan previewDelegatedResult,
) {
	result := <-resultCh
	p.mu.Lock()
	_, state, reason, stateErr := p.completeDelegatedTurnLocked(entryID, result, true)
	p.mu.Unlock()
	if state == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = p.sendStateWithError(ctx, session, state, reason, stateErr)
}

// completeDelegatedTurnLocked finalizes turn state while the caller holds p.mu.
// It returns a request error for immediate rejection before the prompt ack, or
// the terminal state update fields for accepted turns.
func (p *previewFixture) completeDelegatedTurnLocked(
	entryID string,
	result previewDelegatedResult,
	afterAccept bool,
) (*acp.RequestError, wire.SessionState, wire.StopReason, *wire.StateError) {
	text := p.innerConn.finishTurnText()
	p.busy = false
	p.activeInner = false
	if result.err != nil {
		requestErr := previewPromptRequestError(result.err)
		if !afterAccept {
			p.removeHistoryEntryLocked(entryID)
			_ = p.saveHistory()
			return requestErr, "", "", nil
		}
		p.setHistoryTextLocked(entryID, text)
		_ = p.saveHistory()
		return nil, wire.StateIdle, wire.StopReasonError, &wire.StateError{
			Code: requestErr.Code, Message: requestErr.Message,
		}
	}
	p.setHistoryTextLocked(entryID, text)
	_ = p.saveHistory()
	reason := wire.StopReasonEndTurn
	switch result.response.StopReason {
	case acp.StopReasonCancelled:
		reason = wire.StopReasonCancelled
	case acp.StopReasonMaxTokens:
		reason = wire.StopReasonMaxTokens
	case acp.StopReasonMaxTurnRequests:
		reason = wire.StopReasonMaxTurnRequests
	case acp.StopReasonRefusal:
		reason = wire.StopReasonRefusal
	}
	return nil, wire.StateIdle, reason, nil
}

func previewPromptRequestError(err error) *acp.RequestError {
	var requestErr *acp.RequestError
	if errors.As(err, &requestErr) && requestErr != nil {
		return requestErr
	}
	if errors.Is(err, context.Canceled) {
		return acp.NewRequestCancelled(err.Error())
	}
	return acp.NewInternalError(map[string]any{"error": err.Error()})
}

func (p *previewFixture) removeHistoryEntryLocked(entryID string) {
	for index := len(p.history) - 1; index >= 0; index-- {
		if p.history[index].ID == entryID {
			p.history = append(p.history[:index], p.history[index+1:]...)
			return
		}
	}
}

func (p *previewFixture) setHistoryTextLocked(entryID, text string) {
	for index := len(p.history) - 1; index >= 0; index-- {
		if p.history[index].ID == entryID {
			p.history[index].Text = text
			return
		}
	}
}
