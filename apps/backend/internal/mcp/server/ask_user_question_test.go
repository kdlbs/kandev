package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	mcpprofile "github.com/kdlbs/kandev/apps/backend/internal/mcp/profile"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	mcpsrv "github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAskUserQuestion_ToolSchema_RequiresQuestionsArray asserts the tool now
// exposes a "questions" array (not legacy "prompt"/"options" top-level fields).
func TestAskUserQuestion_ToolSchema_RequiresQuestionsArray(t *testing.T) {
	backend := &testBackend{}
	s := newTaskModeServer(t, backend, "task-current")

	toolsMap := s.mcpServer.ListTools()
	tool, ok := toolsMap["ask_user_question_kandev"]
	require.True(t, ok, "ask_user_question tool not registered")

	schema, err := json.Marshal(tool.Tool.InputSchema)
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(schema, &parsed))

	props, ok := parsed["properties"].(map[string]interface{})
	require.True(t, ok, "schema should have properties")
	assert.Contains(t, props, "questions", "schema must expose 'questions'")
	assert.Contains(t, props, "context")
	assert.Contains(t, props, "context_paragraphs")
	assert.NotContains(t, props, "prompt", "legacy 'prompt' must not be top-level anymore")
	assert.NotContains(t, props, "options", "legacy 'options' must not be top-level anymore")
	questions := props[questionsArg].(map[string]interface{})
	items := questions["items"].(map[string]interface{})
	questionProps := items[propsKey].(map[string]interface{})
	assert.Contains(t, questionProps, allowCustomTextArg, "question schema must expose the custom-text policy")

	required, _ := parsed["required"].([]interface{})
	requiredSet := make(map[string]bool)
	for _, r := range required {
		requiredSet[r.(string)] = true
	}
	assert.True(t, requiredSet["questions"], "questions should be required")
}

func TestAskUserQuestion_ConciseContextGuidance(t *testing.T) {
	server := newTaskModeServer(t, &testBackend{}, "task-current")
	tool := server.mcpServer.ListTools()["ask_user_question_kandev"].Tool

	for _, expected := range []string{
		"1-3 short sentences or brief bullets",
		"about 100 words or fewer",
		"full reports, logs, and repeated conversation outside this call, before it",
		"questions and options self-contained",
		"Wait for all answers or rejection",
	} {
		assert.Contains(t, tool.Description, expected)
	}

	schema, err := json.Marshal(tool.InputSchema)
	require.NoError(t, err)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal(schema, &parsed))
	props := parsed["properties"].(map[string]interface{})
	for fieldName, expected := range map[string]string{
		"context":            "Preserved verbatim",
		"context_paragraphs": "overrides context",
	} {
		field := props[fieldName].(map[string]interface{})
		description, ok := field["description"].(string)
		require.True(t, ok, "%s needs a description", fieldName)
		assert.Contains(t, description, expected, fieldName)
		assert.NotContains(t, description, "about 100 words or fewer", fieldName)
	}
}

// TestAskUserQuestion_RejectsLegacyPromptShape ensures payloads using the old
// flat shape return a validation error rather than silently dropping the call.
func TestAskUserQuestion_RejectsLegacyPromptShape(t *testing.T) {
	backend := &testBackend{}
	s := newTaskModeServer(t, backend, "task-current")

	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"prompt": "Which database?",
		"options": []map[string]interface{}{
			{"label": "Postgres", "description": "Relational"},
			{"label": "Mongo", "description": "Document"},
		},
	})
	assert.True(t, result.IsError, "legacy flat shape must surface a validation error")
}

// TestAskUserQuestion_SingleQuestion_PayloadShape exercises the simplest
// happy path: one question with two options.
func TestAskUserQuestion_SingleQuestion_PayloadShape(t *testing.T) {
	backend := &testBackend{
		response: map[string]interface{}{
			"answers": []interface{}{
				map[string]interface{}{
					"question_id":      "q1",
					"selected_options": []interface{}{"q1_opt1"},
				},
			},
		},
	}
	s := newTaskModeServer(t, backend, "task-current")

	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"questions": []map[string]interface{}{
			{
				"id":               "q1",
				"prompt":           "Which database?",
				allowCustomTextArg: false,
				"options": []map[string]interface{}{
					{"label": "Postgres", "description": "Relational"},
					{"label": "Mongo", "description": "Document"},
				},
			},
		},
	})
	require.False(t, result.IsError, "single-question call should succeed")

	assert.Equal(t, ws.ActionMCPAskUserQuestion, backend.lastAction)
	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	questions, ok := payload["questions"].([]map[string]interface{})
	require.True(t, ok, "questions should be normalized to []map")
	require.Len(t, questions, 1)
	assert.Equal(t, "q1", questions[0]["id"])
	assert.Equal(t, false, questions[0][allowCustomTextArg])

	// Result text should be a JSON map keyed by question id.
	require.NotEmpty(t, result.Content)
	textBlock, ok := result.Content[0].(mcplib.TextContent)
	require.True(t, ok)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(textBlock.Text), &parsed))
	q1 := parsed["q1"].(map[string]interface{})
	assert.Equal(t, "q1_opt1", q1["selected_option"])
}

func TestAskUserQuestionRejectsNonBooleanCustomTextPolicy(t *testing.T) {
	server := newTaskModeServer(t, &testBackend{}, "task-current")
	result := callTool(t, server, "ask_user_question_kandev", map[string]interface{}{
		"questions": []map[string]interface{}{{
			"prompt": "Which database?", allowCustomTextArg: "sometimes",
			"options": []map[string]interface{}{
				{"label": "Postgres", "description": "Relational"},
				{"label": "Mongo", "description": "Document"},
			},
		}},
	})
	assert.True(t, result.IsError)
}

func TestAskUserQuestion_PreservesLiteralContextEscapes(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"answers": []interface{}{}}}
	s := newTaskModeServer(t, backend, "task-current")

	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"context": `First paragraph.\n\nSecond paragraph.`,
		"questions": []map[string]interface{}{
			{
				"id":     "q1",
				"prompt": "Continue?",
				"options": []map[string]interface{}{
					{"label": "Yes", "description": "Continue"},
					{"label": "No", "description": "Stop"},
				},
			},
		},
	})
	require.False(t, result.IsError)

	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, `First paragraph.\n\nSecond paragraph.`, payload["context"])
}

func TestAskUserQuestion_JoinsContextParagraphs(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"answers": []interface{}{}}}
	s := newTaskModeServer(t, backend, "task-current")

	result := callTool(t, s, "ask_user_question_kandev", clarificationArgsWithParagraphs())
	require.False(t, result.IsError)

	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "First paragraph.\n\nSecond paragraph.", payload["context"])
}

func TestAskUserQuestion_ContextParagraphsOverrideLegacy(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"answers": []interface{}{}}}
	server := newTaskModeServer(t, backend, "task-current")
	args := clarificationArgsWithParagraphs()
	args["context"] = "Legacy context should be overridden."

	result := callTool(t, server, "ask_user_question_kandev", args)
	require.False(t, result.IsError)
	payload := backend.lastPayload.(map[string]interface{})
	assert.Equal(t, "First paragraph.\n\nSecond paragraph.", payload["context"])
}

func TestAskUserQuestion_EmptyContextParagraphsUsesLegacyContextVerbatim(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"answers": []interface{}{}}}
	server := newTaskModeServer(t, backend, "task-current")
	legacyContext := strings.Repeat("full report line\n", 80)
	args := clarificationArgsWithParagraphs()
	args["context"] = legacyContext
	args["context_paragraphs"] = []string{}

	result := callTool(t, server, "ask_user_question_kandev", args)
	require.False(t, result.IsError)
	payload := backend.lastPayload.(map[string]interface{})
	assert.Equal(t, legacyContext, payload["context"])
}

func TestAskParentQuestion_JoinsContextParagraphs(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{}}
	profile := mcpprofile.New(
		mcpprofile.SurfaceKanbanTask,
		[]mcpprofile.Capability{mcpprofile.CapabilityParentQuestion},
		nil,
	)
	s := NewWithProfile(backend, "child-session", "child-task", 10005, newTestLogger(t), "", false, profile)

	result := callTool(t, s, "ask_parent_question_kandev", clarificationArgsWithParagraphs())
	require.False(t, result.IsError)

	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, "First paragraph.\n\nSecond paragraph.", payload["context"])
}

func clarificationArgsWithParagraphs() map[string]interface{} {
	return map[string]interface{}{
		"context_paragraphs": []string{"First paragraph.", "Second paragraph."},
		"questions": []map[string]interface{}{
			{
				"id":     "q1",
				"prompt": "Continue?",
				"options": []map[string]interface{}{
					{"label": "Yes", "description": "Continue"},
					{"label": "No", "description": "Stop"},
				},
			},
		},
	}
}

// TestAskUserQuestion_MultiQuestion_BuildsMapResponse covers the full multi-q
// path: agent receives a JSON map keyed by every question id.
func TestAskUserQuestion_MultiQuestion_BuildsMapResponse(t *testing.T) {
	backend := &testBackend{
		response: map[string]interface{}{
			"answers": []interface{}{
				map[string]interface{}{
					"question_id":      "db",
					"selected_options": []interface{}{"db_opt1"},
				},
				map[string]interface{}{
					"question_id": "migration",
					"custom_text": "migrate all but flag rows older than 2 years",
				},
				map[string]interface{}{
					"question_id":      "approach",
					"selected_options": []interface{}{"approach_opt2"},
				},
			},
		},
	}
	s := newTaskModeServer(t, backend, "task-current")

	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"questions": []map[string]interface{}{
			{
				"id":     "db",
				"prompt": "Which database?",
				"options": []map[string]interface{}{
					{"label": "Postgres", "description": "Relational"},
					{"label": "Mongo", "description": "Document"},
				},
			},
			{
				"id":     "migration",
				"prompt": "How to migrate?",
				"options": []map[string]interface{}{
					{"label": "Migrate all", "description": "Keep everything"},
					{"label": "Fresh start", "description": "Drop existing"},
				},
			},
			{
				"id":     "approach",
				"prompt": "Iterative or atomic?",
				"options": []map[string]interface{}{
					{"label": "Iterative", "description": "Step by step"},
					{"label": "Atomic", "description": "One big change"},
				},
			},
		},
	})
	require.False(t, result.IsError)

	require.NotEmpty(t, result.Content)
	textBlock, ok := result.Content[0].(mcplib.TextContent)
	require.True(t, ok)
	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(textBlock.Text), &parsed))

	require.Len(t, parsed, 3)
	assert.Equal(t, "db_opt1", parsed["db"].(map[string]interface{})["selected_option"])
	assert.Equal(t, "migrate all but flag rows older than 2 years", parsed["migration"].(map[string]interface{})["custom_text"])
	assert.Equal(t, "approach_opt2", parsed["approach"].(map[string]interface{})["selected_option"])
}

// TestAskUserQuestion_RejectsTooManyQuestions caps the bundle at 4 questions —
// past that the agent should batch the work differently.
func TestAskUserQuestion_RejectsTooManyQuestions(t *testing.T) {
	backend := &testBackend{}
	s := newTaskModeServer(t, backend, "task-current")

	makeQ := func(id string) map[string]interface{} {
		return map[string]interface{}{
			"id":     id,
			"prompt": "anything?",
			"options": []map[string]interface{}{
				{"label": "yes", "description": "y"},
				{"label": "no", "description": "n"},
			},
		}
	}

	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"questions": []map[string]interface{}{
			makeQ("q1"), makeQ("q2"), makeQ("q3"), makeQ("q4"), makeQ("q5"),
		},
	})
	assert.True(t, result.IsError, "more than 4 questions must be rejected")
}

// TestAskUserQuestion_RejectsTooFewOptions guards against degenerate payloads
// (a question with a single option is just an alert, not a real question).
func TestAskUserQuestion_RejectsTooFewOptions(t *testing.T) {
	backend := &testBackend{}
	s := newTaskModeServer(t, backend, "task-current")

	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"questions": []map[string]interface{}{
			{
				"id":     "q1",
				"prompt": "?",
				"options": []map[string]interface{}{
					{"label": "only one", "description": "lonely"},
				},
			},
		},
	})
	assert.True(t, result.IsError, "single-option question must be rejected")
}

// TestAskUserQuestion_RejectionPath returns a friendly text result when the
// user skipped the bundle.
func TestAskUserQuestion_RejectionPath(t *testing.T) {
	backend := &testBackend{
		response: map[string]interface{}{
			"rejected":      true,
			"reject_reason": "User skipped",
		},
	}
	s := newTaskModeServer(t, backend, "task-current")

	result := callTool(t, s, "ask_user_question_kandev", map[string]interface{}{
		"questions": []map[string]interface{}{
			{
				"id":     "q1",
				"prompt": "Which?",
				"options": []map[string]interface{}{
					{"label": "Yes", "description": "y"},
					{"label": "No", "description": "n"},
				},
			},
		},
	})
	require.False(t, result.IsError)

	textBlock, ok := result.Content[0].(mcplib.TextContent)
	require.True(t, ok)
	assert.Contains(t, textBlock.Text, "rejected")
	assert.Contains(t, textBlock.Text, "User skipped")
}

// TestEmitKeepAlivePings_TicksUntilStop verifies the keepalive loop fires send on
// each interval and exits once the stop channel closes.
func TestEmitKeepAlivePings_TicksUntilStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		stop := make(chan struct{})
		calls := 0
		send := func() {
			calls++
			if calls == 3 {
				close(stop)
			}
		}
		emitKeepAlivePings(context.Background(), stop, 20*time.Second, send)
		assert.Equal(t, 3, calls)
	})
}

// TestEmitKeepAlivePings_StopsOnContextCancel verifies a cancelled context tears
// the loop down even if stop never closes.
func TestEmitKeepAlivePings_StopsOnContextCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		stop := make(chan struct{})
		defer close(stop)
		calls := 0
		send := func() {
			calls++
			if calls == 2 {
				cancel()
			}
		}
		emitKeepAlivePings(ctx, stop, 20*time.Second, send)
		assert.Equal(t, 2, calls)
	})
}

// TestEmitKeepAlivePings_Guards ensures the loop returns immediately for a
// non-positive interval or a nil send without spinning or panicking.
func TestEmitKeepAlivePings_Guards(t *testing.T) {
	emitKeepAlivePings(context.Background(), make(chan struct{}), 0, func() {})
	emitKeepAlivePings(context.Background(), make(chan struct{}), time.Second, nil)
}

// blockingAskBackend blocks the ask_user_question round-trip until release is
// closed, simulating a user who takes a long time to answer.
type blockingAskBackend struct {
	release  <-chan struct{}
	response map[string]interface{}
}

func (b *blockingAskBackend) RequestPayload(ctx context.Context, action string, _, result interface{}) error {
	if action == ws.ActionMCPAskUserQuestion {
		select {
		case <-b.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if b.response != nil && result != nil {
		data, _ := json.Marshal(b.response)
		return json.Unmarshal(data, result)
	}
	return nil
}

// TestAskUserQuestion_StreamsKeepAliveDuringWait drives a real Streamable HTTP
// tool call whose backend blocks until the test releases it, and asserts that
// progress notifications stream on the in-flight POST response before the final
// result. This is the regression guard for the agent's MCP client aborting the
// call with "fetch failed" after its idle timeout.
func TestAskUserQuestion_StreamsKeepAliveDuringWait(t *testing.T) {
	prev := toolKeepAliveInterval
	toolKeepAliveInterval = 5 * time.Millisecond
	t.Cleanup(func() { toolKeepAliveInterval = prev })

	release := make(chan struct{})
	backend := &blockingAskBackend{
		release: release,
		response: map[string]interface{}{
			"answers": []interface{}{
				map[string]interface{}{
					"question_id":      "q1",
					"selected_options": []interface{}{"q1_opt1"},
				},
			},
		},
	}

	log := newTestLogger(t)
	s := New(backend, "sess-keepalive", "task-keepalive", 0, log, "", false, ModeTask)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	s.RegisterRoutes(router)
	ts := httptest.NewServer(router)
	defer ts.Close()

	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`
	initResp := postJSONRPC(t, ts.URL+"/mcp", initReq, "")
	require.Equal(t, http.StatusOK, initResp.statusCode, "init: %s", initResp.body)

	callBody := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ask_user_question_kandev","arguments":{"questions":[{"id":"q1","prompt":"Which?","options":[{"label":"A","description":"a"},{"label":"B","description":"b"}]}]}}}`
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(callBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Session-Id", initResp.sessionID)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	scanner := bufio.NewScanner(resp.Body)
	released := false
	progressSeen := 0
	finalSeen := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		switch {
		case strings.Contains(payload, "notifications/progress"):
			progressSeen++
			if !released {
				close(release)
				released = true
			}
		case strings.Contains(payload, `"id":2`):
			finalSeen = true
			assert.Contains(t, payload, "q1_opt1", "final result should carry the answer")
		}
		if finalSeen {
			break
		}
	}
	require.NoError(t, scanner.Err())
	if !released {
		close(release)
	}
	assert.GreaterOrEqual(t, progressSeen, 1, "expected at least one keepalive progress notification")
	assert.True(t, finalSeen, "expected the final tool result to be delivered")
}

// askThroughTransport drives a real tools/call JSON-RPC frame through the mcp-go
// server (hooks included) on behalf of the given client session and returns the
// payload the ask_user_question handler forwarded to the backend.
func askThroughTransport(t *testing.T, s *Server, backend *testBackend, session mcpsrv.ClientSession, rawID string) map[string]interface{} {
	t.Helper()
	ctx := context.Background()
	if session != nil {
		ctx = s.mcpServer.WithContext(ctx, session)
	}
	frame := `{"jsonrpc":"2.0","id":` + rawID + `,"method":"tools/call","params":{"name":"ask_user_question_kandev","arguments":{"questions":[{"prompt":"Which color?","options":[{"label":"Red","description":"R"},{"label":"Blue","description":"B"}]}]}}}`
	response := s.mcpServer.HandleMessage(ctx, []byte(frame))
	raw, err := json.Marshal(response)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "not found")
	require.Equal(t, ws.ActionMCPAskUserQuestion, backend.lastAction)
	payload, ok := backend.lastPayload.(map[string]interface{})
	require.True(t, ok, "backend payload should be a map, got %T", backend.lastPayload)
	return payload
}

func newAskTransportSession(id string) *providerRefreshTestSession {
	return &providerRefreshTestSession{id: id, notifications: make(chan mcplib.JSONRPCNotification, 8)}
}

// TestAskUserQuestion_RetryKeyIsStableForExactTransportRetry proves the
// production path (JSON-RPC frame -> BeforeCallTool hook -> handler -> backend
// payload) forwards the same retry_key when the agent re-sends the same request
// id on the same MCP connection, and a different key otherwise.
func TestAskUserQuestion_RetryKeyIsStableForExactTransportRetry(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"answers": []interface{}{}}}
	s := newTaskModeServer(t, backend, "task-current")
	conn := newAskTransportSession("conn-a")

	first := askThroughTransport(t, s, backend, conn, "7")
	firstKey, _ := first["retry_key"].(string)
	require.NotEmpty(t, firstKey, "retry_key must be forwarded when connection and request id are known")
	assert.Contains(t, firstKey, "conn-a/")
	assert.Contains(t, firstKey, "int64:7")

	retry := askThroughTransport(t, s, backend, conn, "7")
	assert.Equal(t, firstKey, retry["retry_key"], "exact retry must reuse the identity")

	next := askThroughTransport(t, s, backend, conn, "8")
	assert.NotEqual(t, firstKey, next["retry_key"], "a different request id must not alias")

	stringID := askThroughTransport(t, s, backend, conn, `"7"`)
	assert.NotEqual(t, firstKey, stringID["retry_key"], "string and numeric ids are distinct JSON-RPC ids")
}

// TestAskUserQuestion_RetryKeyIsScopedToConnection guards the collision case
// where a reconnecting client restarts its JSON-RPC ids at the same value.
func TestAskUserQuestion_RetryKeyIsScopedToConnection(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"answers": []interface{}{}}}
	s := newTaskModeServer(t, backend, "task-current")

	onA := askThroughTransport(t, s, backend, newAskTransportSession("conn-a"), "1")
	onB := askThroughTransport(t, s, backend, newAskTransportSession("conn-b"), "1")
	require.NotEmpty(t, onA["retry_key"])
	require.NotEmpty(t, onB["retry_key"])
	assert.NotEqual(t, onA["retry_key"], onB["retry_key"])
}

// TestAskUserQuestion_RetryKeyOmittedWithoutConnection keeps the backend on its
// random identity when the call has no client session (direct handler use).
func TestAskUserQuestion_RetryKeyOmittedWithoutConnection(t *testing.T) {
	backend := &testBackend{response: map[string]interface{}{"answers": []interface{}{}}}
	s := newTaskModeServer(t, backend, "task-current")

	payload := askThroughTransport(t, s, backend, nil, "7")
	_, present := payload["retry_key"]
	assert.False(t, present, "retry_key must be absent without a connection scope")
}

func TestStampTransportRequestID_PreservesExistingMeta(t *testing.T) {
	req := &mcplib.CallToolRequest{}
	req.Params.Meta = &mcplib.Meta{ProgressToken: "tok", AdditionalFields: map[string]any{"other": 1}}
	stampTransportRequestID(req, float64(3))
	assert.Equal(t, mcplib.ProgressToken("tok"), req.Params.Meta.ProgressToken)
	assert.Equal(t, 1, req.Params.Meta.AdditionalFields["other"])
	assert.Equal(t, "int64:3", req.Params.Meta.AdditionalFields[transportRequestIDMetaKey])

	stampTransportRequestID(nil, 1)
	untouched := &mcplib.CallToolRequest{}
	stampTransportRequestID(untouched, nil)
	assert.Nil(t, untouched.Params.Meta, "a nil id must not allocate meta")
}

// TestAskUserQuestion_KeepAliveIntervalBelowClientIdleDeadline protects the
// managed-default safety margin described in the timeout design record. The
// <= 60s bound targets the managed 300s watchdog, not every accepted
// MCP_TOOL_TIMEOUT override. An override below this interval remains a
// documented configuration edge. TestAskUserQuestion_StreamsKeepAliveDuringWait
// cannot catch a default-value regression because it overrides the interval.
func TestAskUserQuestion_KeepAliveIntervalBelowClientIdleDeadline(t *testing.T) {
	assert.Greater(t, toolKeepAliveInterval, time.Duration(0), "a non-positive interval disables emitKeepAlivePings entirely")
	assert.LessOrEqual(t, toolKeepAliveInterval, 20*time.Second)
}
