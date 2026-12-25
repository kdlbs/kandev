package orchestrator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

type workflowOwnerModelToolCall struct {
	Summary  string
	ToolName string
}

type workflowOwnerModelIssuedCall struct {
	CallID  string
	Summary string
}

type workflowOwnerModel struct {
	mu          sync.Mutex
	requests    int
	toolCalls   []workflowOwnerModelToolCall
	issuedCalls []workflowOwnerModelIssuedCall
	nextCallID  int
}

func (m *workflowOwnerModel) QueueToolCall(summary string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.toolCalls = append(m.toolCalls, workflowOwnerModelToolCall{Summary: summary})
}

type workflowOwnerModelInvocation struct {
	Kind      string
	Name      string
	Input     string
	Arguments string
}

func (inv workflowOwnerModelInvocation) String() string {
	if inv.Kind == "custom" {
		return inv.Kind + " " + inv.Name + " " + inv.Input
	}
	return inv.Kind + " " + inv.Name + " " + inv.Arguments
}

func (m *workflowOwnerModel) DequeueToolCall(payload map[string]any) (workflowOwnerModelToolCall, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if workflowOwnerRequestIsAuxiliary(payload) || !workflowOwnerRequestExposesTools(payload) ||
		modelRequestHasToolResult(payload) || len(m.toolCalls) == 0 {
		return workflowOwnerModelToolCall{}, false
	}
	call := m.toolCalls[0]
	m.toolCalls = m.toolCalls[1:]
	return call, true
}

func workflowOwnerRequestIsAuxiliary(payload map[string]any) bool {
	if workflowOwnerSubagent(payload) != "" {
		return true
	}
	serialized, _ := json.Marshal(payload)
	text := string(serialized)
	for _, marker := range []string{
		"judging one planned coding-agent action",
		"generate a very short title for a conversation",
		"You name conversations so the user can find them",
		"app-generated request for a suggested next user message",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func workflowOwnerRequestExposesTools(payload map[string]any) bool {
	if tools, ok := payload["tools"].([]any); ok && len(tools) > 0 {
		return true
	}
	input, _ := payload["input"].([]any)
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		if itemType, _ := item["type"].(string); itemType == "additional_tools" {
			return true
		}
	}
	return false
}

func buildWorkflowOwnerModelInvocation(payload map[string]any, call workflowOwnerModelToolCall) workflowOwnerModelInvocation {
	summaryJSON, _ := json.Marshal(map[string]any{"summary": call.Summary})
	arguments := string(summaryJSON)
	if workflowOwnerRequestUsesCodexExec(payload) {
		namespace := workflowOwnerRequestMCPNamespace(payload, "mcp__kandev")
		toolName := namespace + "__step_complete_kandev"
		return workflowOwnerModelInvocation{
			Kind:  "custom",
			Name:  "exec",
			Input: "await tools." + toolName + "(" + arguments + ");",
		}
	}
	if workflowOwnerRequestUsesOpenCodeExecute(payload) {
		namespace := workflowOwnerRequestMCPNamespace(payload, "kandev")
		code := "return await tools." + namespace + ".step_complete_kandev(" + arguments + ");"
		encoded, _ := json.Marshal(map[string]any{"code": code})
		return workflowOwnerModelInvocation{
			Kind:      "function",
			Name:      "execute",
			Arguments: string(encoded),
		}
	}
	name := call.ToolName
	if name == "" {
		name = workflowOwnerExposedToolName(payload)
	}
	return workflowOwnerModelInvocation{Kind: "function", Name: name, Arguments: arguments}
}

func workflowOwnerExposedToolName(payload map[string]any) string {
	tools, _ := payload["tools"].([]any)
	for _, raw := range tools {
		tool, _ := raw.(map[string]any)
		if name, _ := tool["name"].(string); strings.HasSuffix(strings.ToLower(name), "step_complete_kandev") {
			return name
		}
		if function, ok := tool["function"].(map[string]any); ok {
			if name, _ := function["name"].(string); strings.HasSuffix(strings.ToLower(name), "step_complete_kandev") {
				return name
			}
		}
	}
	return "step_complete_kandev"
}

func workflowOwnerRequestMCPNamespace(payload map[string]any, fallback string) string {
	serialized, _ := json.Marshal(payload)
	text := string(serialized)
	pattern := regexp.MustCompile(`- (mcp__[A-Za-z0-9_]+)`)
	if fallback == "kandev" {
		pattern = regexp.MustCompile(`- (kandev)\b`)
	}
	match := pattern.FindStringSubmatch(text)
	if len(match) == 2 {
		return match[1]
	}
	return fallback
}

func workflowOwnerRequestUsesCodexExec(payload map[string]any) bool {
	input, _ := payload["input"].([]any)
	for _, raw := range input {
		item, _ := raw.(map[string]any)
		if itemType, _ := item["type"].(string); itemType != "additional_tools" {
			continue
		}
		tools, _ := item["tools"].([]any)
		for _, rawTool := range tools {
			tool, _ := rawTool.(map[string]any)
			if name, _ := tool["name"].(string); name != "functions" {
				continue
			}
			nested, _ := tool["tools"].([]any)
			for _, rawNested := range nested {
				nestedTool, _ := rawNested.(map[string]any)
				if name, _ := nestedTool["name"].(string); name == "exec" {
					return true
				}
			}
		}
	}
	return false
}

func workflowOwnerRequestUsesOpenCodeExecute(payload map[string]any) bool {
	tools, _ := payload["tools"].([]any)
	for _, raw := range tools {
		tool, _ := raw.(map[string]any)
		function, _ := tool["function"].(map[string]any)
		if name, _ := function["name"].(string); name == "execute" {
			return true
		}
	}
	return false
}

func modelRequestHasToolResult(payload map[string]any) bool {
	if messages, ok := payload["messages"].([]any); ok && len(messages) > 0 {
		last, _ := messages[len(messages)-1].(map[string]any)
		if role, _ := last["role"].(string); role == "tool" {
			return true
		}
	}
	if input, ok := payload["input"].([]any); ok && len(input) > 0 {
		last, _ := input[len(input)-1].(map[string]any)
		itemType, _ := last["type"].(string)
		if itemType == "function_call_output" || itemType == "custom_tool_call_output" || itemType == "tool_result" {
			return true
		}
		if role, _ := last["role"].(string); itemType == "message" && role == "tool" {
			return true
		}
	}
	return false
}

type workflowOwnerMCPProbe struct {
	mu      sync.Mutex
	methods []string
}

func (p *workflowOwnerMCPProbe) Methods() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.methods...)
}

func (p *workflowOwnerMCPProbe) middleware(c *gin.Context) {
	if c.Request.URL.Path == "/mcp" {
		p.recordRequestMethod(c.Request)
	}
	c.Next()
}

func (p *workflowOwnerMCPProbe) recordRequestMethod(request *http.Request) {
	body, err := io.ReadAll(io.LimitReader(request.Body, 1<<20))
	if err != nil {
		return
	}
	request.Body = io.NopCloser(bytes.NewReader(body))
	method, ok := workflowOwnerRequestMethod(body)
	if !ok {
		return
	}
	p.mu.Lock()
	p.methods = append(p.methods, method)
	p.mu.Unlock()
}

func workflowOwnerRequestMethod(body []byte) (string, bool) {
	var request map[string]any
	if err := json.Unmarshal(body, &request); err != nil {
		return "", false
	}
	method, ok := request["method"].(string)
	return method, ok
}

func newWorkflowOwnerModel() *workflowOwnerModel {
	return &workflowOwnerModel{}
}

func (m *workflowOwnerModel) RequestCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.requests
}

func (m *workflowOwnerModel) IssuedCalls() []workflowOwnerModelIssuedCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]workflowOwnerModelIssuedCall(nil), m.issuedCalls...)
}

func (m *workflowOwnerModel) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/models") {
		writeWorkflowOwnerJSON(w, http.StatusOK, map[string]any{"data": []any{map[string]any{"id": "workflow-owner-test", "object": "model"}}})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(w, "unsupported request", http.StatusMethodNotAllowed)
		return
	}
	defer func() { _ = request.Body.Close() }()
	rawBody, _ := io.ReadAll(request.Body)
	var payload map[string]any
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		http.Error(w, "invalid model request", http.StatusBadRequest)
		return
	}
	toolCall, callTool := m.DequeueToolCall(payload)
	m.mu.Lock()
	m.requests++
	callID := ""
	if callTool {
		m.nextCallID++
		callID = fmt.Sprintf("workflow-owner-call-%d", m.nextCallID)
		m.issuedCalls = append(m.issuedCalls, workflowOwnerModelIssuedCall{
			CallID: callID, Summary: toolCall.Summary,
		})
	}
	m.mu.Unlock()
	invocation := workflowOwnerModelInvocation{}
	if callTool {
		invocation = buildWorkflowOwnerModelInvocation(payload, toolCall)
	}
	writeWorkflowOwnerModelResponse(
		w, request, invocation, workflowOwnerFinalText(request, payload), callTool,
		modelRequestStreaming(payload), callID,
	)
}

func workflowOwnerFinalText(request *http.Request, payload map[string]any) string {
	serialized, _ := json.Marshal(payload)
	text := string(serialized)
	if workflowOwnerSubagent(payload) == "guardian" ||
		strings.Contains(text, "judging one planned coding-agent action") {
		return `{"outcome":"allow","risk_level":"low","user_authorization":"high","rationale":"The explicit prompt authorizes the local workflow completion tool call."}`
	}
	if strings.Contains(text, "app-generated request for a suggested next user message") {
		return `{"suggestion":null}`
	}
	if strings.Contains(text, "generate a very short title for a conversation") {
		if strings.HasSuffix(request.URL.Path, "/responses") {
			return `{"title":"Workflow owner completion"}`
		}
		return "Workflow owner completion"
	}
	if strings.Contains(text, "You name conversations so the user can find them") {
		return "Workflow owner completion"
	}
	return "The owner signal is complete."
}

func workflowOwnerSubagent(payload map[string]any) string {
	metadata, _ := payload["client_metadata"].(map[string]any)
	subagent, _ := metadata["x-openai-subagent"].(string)
	return subagent
}

func modelRequestStreaming(payload map[string]any) bool {
	stream, _ := payload["stream"].(bool)
	return stream
}

func writeWorkflowOwnerModelResponse(
	w http.ResponseWriter, request *http.Request, invocation workflowOwnerModelInvocation,
	content string, callTool, streaming bool, callID string,
) {
	if strings.HasSuffix(request.URL.Path, "/responses") {
		writeWorkflowOwnerResponsesResponse(w, invocation, content, callTool, streaming, callID)
		return
	}
	writeWorkflowOwnerChatResponse(w, invocation, content, callTool, streaming, callID)
}

func writeWorkflowOwnerJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeWorkflowOwnerChatResponse(
	w http.ResponseWriter, invocation workflowOwnerModelInvocation, content string, callTool, streaming bool, callID string,
) {
	responseID := "chatcmpl-workflow-owner"
	message := map[string]any{"role": "assistant", "content": content}
	finishReason := "stop"
	if callTool {
		message["content"] = nil
		message["tool_calls"] = []any{map[string]any{
			"id": callID, "type": "function",
			"function": map[string]any{"name": invocation.Name, "arguments": invocation.Arguments},
		}}
		finishReason = "tool_calls"
	}
	if !streaming {
		writeWorkflowOwnerJSON(w, http.StatusOK, map[string]any{
			"id": responseID, "object": "chat.completion", "created": 1, "model": "workflow-owner-test",
			"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finishReason}},
		})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	writeWorkflowOwnerSSE(w, flusher, map[string]any{"id": responseID, "object": "chat.completion.chunk", "created": 1, "model": "workflow-owner-test", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant"}, "finish_reason": nil}}})
	if callTool {
		writeWorkflowOwnerSSE(w, flusher, map[string]any{"id": responseID, "object": "chat.completion.chunk", "created": 1, "model": "workflow-owner-test", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": callID, "type": "function", "function": map[string]any{"name": invocation.Name, "arguments": invocation.Arguments}}}}, "finish_reason": nil}}})
	} else {
		writeWorkflowOwnerSSE(w, flusher, map[string]any{"id": responseID, "object": "chat.completion.chunk", "created": 1, "model": "workflow-owner-test", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": content}, "finish_reason": nil}}})
	}
	writeWorkflowOwnerSSE(w, flusher, map[string]any{"id": responseID, "object": "chat.completion.chunk", "created": 1, "model": "workflow-owner-test", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finishReason}}})
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func writeWorkflowOwnerResponsesResponse(
	w http.ResponseWriter, invocation workflowOwnerModelInvocation, content string, callTool, streaming bool, callID string,
) {
	output := map[string]any{
		"id": "workflow-owner-message", "type": "message", "role": "assistant",
		"content": []any{map[string]any{"type": "output_text", "text": content}},
	}
	if callTool {
		switch invocation.Kind {
		case "custom":
			output = map[string]any{
				"id": "workflow-owner-function-" + callID, "type": "custom_tool_call", "call_id": callID,
				"name": invocation.Name, "input": invocation.Input,
			}
		default:
			output = map[string]any{
				"id": "workflow-owner-function-" + callID, "type": "function_call", "call_id": callID,
				"name": invocation.Name, "arguments": invocation.Arguments,
			}
		}
	}
	response := map[string]any{
		"id": "resp-workflow-owner", "object": "response", "status": "completed",
		"model": "workflow-owner-test", "output": []any{output},
		"usage": map[string]any{"input_tokens": 12, "output_tokens": 5, "total_tokens": 17},
	}
	if !streaming {
		writeWorkflowOwnerJSON(w, http.StatusOK, response)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	writeWorkflowOwnerResponseEvent(w, flusher, "response.created", map[string]any{
		"type": "response.created", "response": map[string]any{"id": response["id"], "object": "response", "status": "in_progress", "output": []any{}},
	})
	writeWorkflowOwnerResponseEvent(w, flusher, "response.output_item.added", map[string]any{
		"type": "response.output_item.added", "output_index": 0, "item": output,
	})
	switch {
	case callTool && invocation.Kind == "custom":
		writeWorkflowOwnerResponseEvent(w, flusher, "response.custom_tool_call_input.delta", map[string]any{
			"type": "response.custom_tool_call_input.delta", "item_id": output["id"], "output_index": 0, "delta": invocation.Input,
		})
		writeWorkflowOwnerResponseEvent(w, flusher, "response.custom_tool_call_input.done", map[string]any{
			"type": "response.custom_tool_call_input.done", "item_id": output["id"], "output_index": 0, "input": invocation.Input,
		})
	case callTool:
		writeWorkflowOwnerResponseEvent(w, flusher, "response.function_call_arguments.delta", map[string]any{
			"type": "response.function_call_arguments.delta", "item_id": output["id"], "output_index": 0, "delta": invocation.Arguments,
		})
		writeWorkflowOwnerResponseEvent(w, flusher, "response.function_call_arguments.done", map[string]any{
			"type": "response.function_call_arguments.done", "item_id": output["id"], "output_index": 0, "arguments": invocation.Arguments,
		})
	default:
		writeWorkflowOwnerResponseEvent(w, flusher, "response.output_text.delta", map[string]any{
			"type": "response.output_text.delta", "item_id": output["id"], "output_index": 0, "content_index": 0, "delta": content,
		})
	}
	writeWorkflowOwnerResponseEvent(w, flusher, "response.output_item.done", map[string]any{
		"type": "response.output_item.done", "output_index": 0, "item": output,
	})
	writeWorkflowOwnerResponseEvent(w, flusher, "response.completed", map[string]any{"type": "response.completed", "response": response})
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func writeWorkflowOwnerSSE(w io.Writer, flusher http.Flusher, value any) {
	data, _ := json.Marshal(value)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	if flusher != nil {
		flusher.Flush()
	}
}

func writeWorkflowOwnerResponseEvent(w io.Writer, flusher http.Flusher, event string, value any) {
	data, _ := json.Marshal(value)
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	if flusher != nil {
		flusher.Flush()
	}
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func ptr[T any](value T) *T {
	return &value
}
