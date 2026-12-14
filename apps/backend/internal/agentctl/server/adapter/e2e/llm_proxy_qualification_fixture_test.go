//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	llmproxyserver "github.com/kdlbs/kandev/apps/backend/internal/agentctl/llmproxy"
	agentctltypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/llmproxy"
)

// qualificationFixture is the trusted TLS upstream for the real-CLI proxy
// qualification. It answers only provider endpoints, requires the exact
// generation-scoped synthetic upstream key on every request, and records the
// request shape so the test can prove path, auth, and history behavior.
type qualificationFixture struct {
	server *httptest.Server

	mu               sync.Mutex
	currentKey       string
	authKind         agentctltypes.AuthKind
	keyByGeneration  map[int]string
	authByGeneration map[int]agentctltypes.AuthKind
	requests         []qualificationFixtureRequest
	gates            map[int]*qualificationTerminalGate
	disableGate      bool
}

var qualificationTerminalGateTimeout = 60 * time.Second

type qualificationTerminalGate struct {
	ch       chan struct{}
	once     sync.Once
	aborted  bool
	timedOut bool
}

type qualificationFixtureRequest struct {
	Generation int
	Method     string
	Path       string
	Query      string
	AuthHeader string
	APIKey     string
	GoogleKey  string
	Model      string
	Body       []byte
	Title      bool
}

const (
	qualificationTurnOnePrompt = "Reply with the first qualification marker only."
	qualificationTurnOneMarker = "alpha-qualification-marker"
	qualificationTurnTwoPrompt = "Reply with the second qualification marker only."
	qualificationTurnTwoMarker = "beta-qualification-marker"
	qualificationHistoryMarker = qualificationTurnOneMarker
)

func newQualificationFixture(t *testing.T) *qualificationFixture {
	t.Helper()
	fixture := &qualificationFixture{
		keyByGeneration:  map[int]string{},
		authByGeneration: map[int]agentctltypes.AuthKind{},
		gates:            map[int]*qualificationTerminalGate{},
	}
	fixture.server = httptest.NewTLSServer(http.HandlerFunc(fixture.handle))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (f *qualificationFixture) startGeneration(generation int, upstreamKey string, authKind agentctltypes.AuthKind) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keyByGeneration[generation] = upstreamKey
	f.authByGeneration[generation] = authKind
	f.currentKey = upstreamKey
	f.authKind = authKind
	f.gates[generation] = &qualificationTerminalGate{ch: make(chan struct{})}
}

// releaseTerminal lets the fixture send the terminal streaming event only
// after the harness observed a normalized text update.
func (f *qualificationFixture) releaseTerminal(generation int) {
	f.mu.Lock()
	gate := f.gates[generation]
	f.mu.Unlock()
	if gate != nil {
		gate.once.Do(func() { close(gate.ch) })
	}
}

// abortTerminal releases a gated stream without sending terminal frames. The
// client sees an incomplete response and the qualification fails.
func (f *qualificationFixture) abortTerminal(generation int) {
	f.mu.Lock()
	gate := f.gates[generation]
	if gate != nil {
		gate.aborted = true
	}
	f.mu.Unlock()
	if gate != nil {
		gate.once.Do(func() { close(gate.ch) })
	}
}

func (f *qualificationFixture) terminalTimedOut(generation int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	gate := f.gates[generation]
	return gate != nil && gate.timedOut
}

func (f *qualificationFixture) waitTerminal(generation int) bool {
	f.mu.Lock()
	gate := f.gates[generation]
	disabled := f.disableGate
	f.mu.Unlock()
	if disabled || gate == nil {
		return true
	}
	f.mu.Lock()
	timedOut := gate.timedOut
	f.mu.Unlock()
	if timedOut {
		return false
	}
	select {
	case <-gate.ch:
		f.mu.Lock()
		aborted := gate.aborted
		f.mu.Unlock()
		return !aborted
	case <-time.After(qualificationTerminalGateTimeout):
		f.mu.Lock()
		gate.timedOut = true
		f.mu.Unlock()
		return false
	}
}

// disableTerminalGates is used by the transport-only harness self-test, which
// does not run a real CLI event collector to release the stream boundary.
func (f *qualificationFixture) disableTerminalGates() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disableGate = true
}

func (f *qualificationFixture) generationRequests(generation int) []qualificationFixtureRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]qualificationFixtureRequest, 0, len(f.requests))
	for _, request := range f.requests {
		if request.Generation == generation {
			out = append(out, request)
		}
	}
	return out
}

func (f *qualificationFixture) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	key := f.currentKey
	authKind := f.authKind
	generation := 0
	for candidate, candidateKey := range f.keyByGeneration {
		if candidateKey == key {
			generation = candidate
			break
		}
	}
	f.mu.Unlock()

	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	apiKey := strings.TrimSpace(r.Header.Get("X-Api-Key"))
	googleKey := strings.TrimSpace(r.Header.Get("X-Goog-Api-Key"))
	authorized := false
	switch authKind {
	case agentctltypes.AuthXAPIKey:
		authorized = apiKey == key && authHeader == "" && googleKey == ""
	case agentctltypes.AuthGoogleAPIKey:
		authorized = googleKey == key && authHeader == "" && apiKey == ""
	default:
		authorized = authHeader == "Bearer "+key && apiKey == "" && googleKey == ""
	}
	if key == "" || !authorized {
		http.Error(w, `{"error":{"message":"unauthorized"}}`, http.StatusUnauthorized)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, "request body unavailable", http.StatusBadRequest)
		return
	}
	var envelope struct {
		Model string `json:"model"`
	}
	_ = json.Unmarshal(body, &envelope)
	request := qualificationFixtureRequest{
		Generation: generation,
		Method:     r.Method,
		Path:       r.URL.Path,
		Query:      r.URL.RawQuery,
		AuthHeader: authHeader,
		APIKey:     apiKey,
		GoogleKey:  googleKey,
		Model:      envelope.Model,
		Body:       body,
	}
	request.Title = isQualificationTitleRequest(body)

	f.mu.Lock()
	f.requests = append(f.requests, request)
	f.mu.Unlock()

	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models"):
		writeQualificationModels(w)
	case strings.HasSuffix(r.URL.Path, "/responses"):
		writeQualificationResponses(w, f, generation, body)
	case strings.HasSuffix(r.URL.Path, "/messages/count_tokens"):
		writeQualificationJSON(w, map[string]any{"input_tokens": 24})
	case strings.HasSuffix(r.URL.Path, "/messages"):
		writeQualificationMessages(w, f, generation, body)
	case strings.HasSuffix(r.URL.Path, "/chat/completions"):
		writeQualificationChat(w, f, generation, body)
	default:
		http.NotFound(w, r)
	}
}

func isQualificationTitleRequest(body []byte) bool {
	text := string(body)
	return strings.Contains(text, "Write the title") || strings.Contains(text, "generate a title")
}

func qualificationAnswer(body []byte, markerOne, markerTwo string) string {
	text := string(body)
	switch {
	case strings.Contains(text, qualificationTurnTwoPrompt) || strings.Contains(text, qualificationTurnTwoMarker):
		return markerTwo
	case strings.Contains(text, qualificationTurnOnePrompt) || strings.Contains(text, qualificationTurnOneMarker):
		return markerOne
	default:
		return markerOne
	}
}

func writeQualificationModels(w http.ResponseWriter) {
	now := time.Now().Unix()
	writeQualificationJSON(w, map[string]any{
		"object": "list",
		"data": []any{
			map[string]any{"id": "gpt-4o-mini", "object": "model", "created": now, "owned_by": "kandev-qualification"},
			map[string]any{"id": "claude-sonnet-4-5", "object": "model", "created": now, "owned_by": "kandev-qualification"},
		},
	})
}

func writeQualificationJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func writeQualificationSSE(w http.ResponseWriter, events []qualificationSSEEvent) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, _ := w.(http.Flusher)
	for _, event := range events {
		if event.Name != "" {
			_, _ = fmt.Fprintf(w, "event: %s\n", event.Name)
		}
		payload, err := json.Marshal(event.Data)
		if err != nil {
			continue
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		if flusher != nil {
			flusher.Flush()
		}
	}
}

type qualificationSSEEvent struct {
	Name string
	Data any
}

func writeQualificationResponses(w http.ResponseWriter, fixture *qualificationFixture, generation int, body []byte) {
	answer := qualificationAnswer(body, qualificationTurnOneMarker, qualificationTurnTwoMarker)
	id := "resp_qualification"
	item := map[string]any{
		"id": "msg_qualification", "type": "message", "status": "completed", "role": "assistant",
		"content": []any{map[string]any{"type": "output_text", "text": answer, "annotations": []any{}}},
	}
	stream := []qualificationSSEEvent{
		{Name: "response.created", Data: map[string]any{"type": "response.created", "sequence_number": 0,
			"response": map[string]any{"id": id, "object": "response", "status": "in_progress", "model": "gpt-4o-mini", "output": []any{}}}},
		{Name: "response.output_item.added", Data: map[string]any{"type": "response.output_item.added", "sequence_number": 1,
			"output_index": 0, "item": map[string]any{"id": "msg_qualification", "type": "message", "status": "in_progress", "role": "assistant", "content": []any{}}}},
		{Name: "response.content_part.added", Data: map[string]any{"type": "response.content_part.added", "sequence_number": 2,
			"item_id": "msg_qualification", "output_index": 0, "content_index": 0, "part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}}}},
		{Name: "response.output_text.delta", Data: map[string]any{"type": "response.output_text.delta", "sequence_number": 3,
			"item_id": "msg_qualification", "output_index": 0, "content_index": 0, "delta": answer}},
	}
	terminal := []qualificationSSEEvent{
		{Name: "response.output_text.done", Data: map[string]any{"type": "response.output_text.done", "sequence_number": 4,
			"item_id": "msg_qualification", "output_index": 0, "content_index": 0, "text": answer}},
		{Name: "response.content_part.done", Data: map[string]any{"type": "response.content_part.done", "sequence_number": 5,
			"item_id": "msg_qualification", "output_index": 0, "content_index": 0, "part": map[string]any{"type": "output_text", "text": answer, "annotations": []any{}}}},
		{Name: "response.output_item.done", Data: map[string]any{"type": "response.output_item.done", "sequence_number": 6, "output_index": 0, "item": item}},
		{Name: "response.completed", Data: map[string]any{"type": "response.completed", "sequence_number": 7,
			"response": map[string]any{"id": id, "object": "response", "status": "completed", "model": "gpt-4o-mini", "output": []any{item},
				"usage": map[string]any{"input_tokens": 24, "output_tokens": 8, "total_tokens": 32}}}},
	}
	writeQualificationSSE(w, stream)
	if !isQualificationTitleRequest(body) && !fixture.waitTerminal(generation) {
		return
	}
	writeQualificationTerminalSSE(w, terminal)
}

func writeQualificationTerminalSSE(w http.ResponseWriter, events []qualificationSSEEvent) {
	flusher, _ := w.(http.Flusher)
	for _, event := range events {
		if event.Name != "" {
			_, _ = fmt.Fprintf(w, "event: %s\n", event.Name)
		}
		payload, err := json.Marshal(event.Data)
		if err != nil {
			continue
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func writeQualificationMessages(w http.ResponseWriter, fixture *qualificationFixture, generation int, body []byte) {
	answer := qualificationAnswer(body, qualificationTurnOneMarker, qualificationTurnTwoMarker)
	title := isQualificationTitleRequest(body)
	if title {
		answer = "Qualification session"
	}
	stream := []qualificationSSEEvent{
		{Name: "message_start", Data: map[string]any{"type": "message_start", "message": map[string]any{
			"id": "msg_qualification", "type": "message", "role": "assistant", "model": "claude-sonnet-4-5",
			"content": []any{}, "stop_reason": nil, "stop_sequence": nil,
			"usage": map[string]any{"input_tokens": 24, "output_tokens": 1}}}},
		{Name: "content_block_start", Data: map[string]any{"type": "content_block_start", "index": 0,
			"content_block": map[string]any{"type": "text", "text": ""}}},
		{Name: "content_block_delta", Data: map[string]any{"type": "content_block_delta", "index": 0,
			"delta": map[string]any{"type": "text_delta", "text": answer}}},
	}
	terminal := []qualificationSSEEvent{
		{Name: "content_block_stop", Data: map[string]any{"type": "content_block_stop", "index": 0}},
		{Name: "message_delta", Data: map[string]any{"type": "message_delta",
			"delta": map[string]any{"stop_reason": "end_turn", "stop_sequence": nil},
			"usage": map[string]any{"output_tokens": 8}}},
		{Name: "message_stop", Data: map[string]any{"type": "message_stop"}},
	}
	writeQualificationSSE(w, stream)
	if !title && !fixture.waitTerminal(generation) {
		return
	}
	writeQualificationTerminalSSE(w, terminal)
}

func writeQualificationChat(w http.ResponseWriter, fixture *qualificationFixture, generation int, body []byte) {
	answer := qualificationAnswer(body, qualificationTurnOneMarker, qualificationTurnTwoMarker)
	model := "gpt-4o-mini"
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	first, _ := json.Marshal(map[string]any{
		"id": "chatcmpl-qualification", "object": "chat.completion.chunk", "created": 1, "model": model,
		"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"role": "assistant", "content": answer}, "finish_reason": nil}},
	})
	_, _ = fmt.Fprintf(w, "data: %s\n\n", first)
	if flusher != nil {
		flusher.Flush()
	}
	if !fixture.waitTerminal(generation) {
		return
	}
	last, _ := json.Marshal(map[string]any{
		"id": "chatcmpl-qualification", "object": "chat.completion.chunk", "created": 1, "model": model,
		"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
	})
	_, _ = fmt.Fprintf(w, "data: %s\n\n", last)
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

// TestLLMProxyQualificationStreamingControls proves a buffered/missing text
// update and a missing completion event fail closed instead of passing on a
// timeout.
func TestLLMProxyQualificationStreamingControls(t *testing.T) {
	fixture := newQualificationFixture(t)
	fixture.startGeneration(1, "sk-stream-control", agentctltypes.AuthBearer)
	previousGate := qualificationTerminalGateTimeout
	qualificationTerminalGateTimeout = 30 * time.Millisecond
	t.Cleanup(func() { qualificationTerminalGateTimeout = previousGate })
	if fixture.waitTerminal(1) {
		t.Fatal("terminal event was released without a normalized text update")
	}
	if !fixture.terminalTimedOut(1) {
		t.Fatal("terminal gate timeout was not recorded")
	}

	previousCompletion := qualificationCompletionTimeout
	qualificationCompletionTimeout = 30 * time.Millisecond
	t.Cleanup(func() { qualificationCompletionTimeout = previousCompletion })
	collector := &qualificationCollector{signal: make(chan struct{}, 1)}
	if collector.waitForComplete(context.Background(), 1) {
		t.Fatal("missing completion event was treated as success")
	}
}

// TestLLMProxyQualificationBufferedTextFailsClosed proves a provider stream
// that emits text but never a terminal frame cannot satisfy qualification.
func TestLLMProxyQualificationBufferedTextFailsClosed(t *testing.T) {
	fixture := newQualificationFixture(t)
	key := qualificationUpstreamKey(t, 1)
	proxy, _ := installQualificationProxy(t, fixture, 1, "/openai", key, qualificationOwner(), 1)
	env, err := proxy.BeginProcess()
	if err != nil {
		t.Fatalf("start buffered-text proxy: %v", err)
	}
	previous := qualificationTerminalGateTimeout
	qualificationTerminalGateTimeout = 50 * time.Millisecond
	t.Cleanup(func() { qualificationTerminalGateTimeout = previous })

	req, err := http.NewRequest(http.MethodPost, proxy.Endpoint()+"/openai/responses", strings.NewReader(`{"model":"gpt-4o-mini","input":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+env[llmproxyserver.EnvToken])
	resp, err := qualificationHTTPClient().Do(req)
	if err != nil {
		t.Fatalf("call buffered-text proxy: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if bytes.Contains(body, []byte("response.completed")) {
		t.Fatal("buffered-text stream released a terminal event")
	}
	if !fixture.terminalTimedOut(1) {
		t.Fatal("buffered-text gate timeout was not recorded")
	}
	second, err := http.NewRequest(http.MethodPost, proxy.Endpoint()+"/openai/responses", strings.NewReader(`{"model":"gpt-4o-mini","input":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	second.Header.Set("Authorization", "Bearer "+env[llmproxyserver.EnvToken])
	secondResp, err := qualificationHTTPClient().Do(second)
	if err != nil {
		t.Fatalf("retry buffered-text proxy: %v", err)
	}
	defer func() { _ = secondResp.Body.Close() }()
	retryBody, _ := io.ReadAll(secondResp.Body)
	if bytes.Contains(retryBody, []byte("response.completed")) {
		t.Fatal("retry after a timed-out stream released a terminal event")
	}
}
