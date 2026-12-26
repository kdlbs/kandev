//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	commonopencodeplugin "github.com/kandev/kandev/internal/common/opencodeplugin"
	"github.com/kandev/kandev/pkg/agent"
)

const openCodeContextModelLimit = 200000

type openCodeContextUsage struct {
	Prompt     int
	Completion int
	Cached     int
	Reasoning  int
	Total      int64
}

func (u openCodeContextUsage) json() map[string]any {
	return map[string]any{
		"prompt_tokens":         u.Prompt,
		"completion_tokens":     u.Completion,
		"total_tokens":          u.Prompt + u.Completion,
		"prompt_tokens_details": map[string]any{"cached_tokens": u.Cached},
		"completion_tokens_details": map[string]any{
			"reasoning_tokens": u.Reasoning,
		},
	}
}

var (
	contextUsageStep1 = openCodeContextUsage{Prompt: 100, Completion: 20, Cached: 10, Reasoning: 5, Total: 120}
	contextUsageStep2 = openCodeContextUsage{Prompt: 200, Completion: 50, Cached: 20, Reasoning: 10, Total: 250}
	contextUsageFinal = openCodeContextUsage{Prompt: 300, Completion: 80, Cached: 30, Reasoning: 15, Total: 380}
)

type openCodeContextProvider struct {
	server     *httptest.Server
	release    chan struct{}
	releaseOne sync.Once
	autoFinal  bool

	mu                  sync.Mutex
	requests            int
	secondStepResponded time.Time
}

func (p *openCodeContextProvider) secondStepResponseTime() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.secondStepResponded
}

func newOpenCodeContextProvider(t *testing.T, autoFinal bool) *openCodeContextProvider {
	t.Helper()
	provider := &openCodeContextProvider{
		release:   make(chan struct{}),
		autoFinal: autoFinal,
	}
	if autoFinal {
		close(provider.release)
	}
	provider.server = httptest.NewServer(http.HandlerFunc(provider.handle))
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *openCodeContextProvider) releaseFinal() {
	p.releaseOne.Do(func() { close(p.release) })
}

func (p *openCodeContextProvider) handle(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/models") {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"object":"list","data":[{"id":"gpt-4o-mini","object":"model","created":1,"owned_by":"kandev-e2e"}]}`))
		return
	}
	if request.Method != http.MethodPost || !strings.HasSuffix(request.URL.Path, "/chat/completions") {
		http.NotFound(writer, request)
		return
	}
	body, err := ioReadAll(request)
	if err != nil {
		http.Error(writer, "request body unavailable", http.StatusBadRequest)
		return
	}
	var payload struct {
		Stream   bool   `json:"stream"`
		Model    string `json:"model"`
		Messages []struct {
			Role string `json:"role"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(writer, "invalid chat request", http.StatusBadRequest)
		return
	}
	if bytes.Contains(body, []byte("You name conversations")) {
		writeOpenCodeContextText(writer, payload.Stream, payload.Model, "Context fixture")
		return
	}
	toolResults := 0
	for _, message := range payload.Messages {
		if message.Role == "tool" {
			toolResults++
		}
	}
	p.mu.Lock()
	p.requests++
	p.mu.Unlock()
	switch toolResults {
	case 0:
		writeOpenCodeContextToolCall(
			writer, payload.Stream, payload.Model, "call-context-0", "echo context-step-0", contextUsageStep1,
		)
	case 1:
		select {
		case <-time.After(2 * time.Second):
		case <-request.Context().Done():
			return
		}
		writeOpenCodeContextToolCall(
			writer, payload.Stream, payload.Model, "call-context-1", "echo context-step-1", contextUsageStep2,
		)
		p.mu.Lock()
		p.secondStepResponded = time.Now()
		p.mu.Unlock()
	default:
		select {
		case <-p.release:
		case <-request.Context().Done():
			return
		}
		writeOpenCodeContextText(writer, payload.Stream, payload.Model, "Context final answer.")
	}
}

func writeOpenCodeContextToolCall(
	writer http.ResponseWriter, stream bool, model, callID, command string, usage openCodeContextUsage,
) {
	if !stream {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"id": "chatcmpl-kandev-context", "object": "chat.completion", "created": 1, "model": model,
			"choices": []any{map[string]any{
				"index": 0,
				"message": map[string]any{
					"role": "assistant", "content": nil,
					"tool_calls": []any{map[string]any{
						"id": callID, "type": "function",
						"function": map[string]any{
							"name": "shell", "arguments": fmt.Sprintf(`{"command":%q}`, command),
						},
					}},
				},
				"finish_reason": "tool_calls",
			}},
			"usage": usage.json(),
		})
		return
	}
	writer.Header().Set("Content-Type", "text/event-stream")
	arguments := fmt.Sprintf(`{"command":%q}`, command)
	writeOpenCodeContextChunk(writer, model, usage, map[string]any{
		"role": "assistant",
		"tool_calls": []any{map[string]any{
			"index": 0, "id": callID, "type": "function",
			"function": map[string]any{"name": "shell", "arguments": arguments},
		}},
	}, nil)
	writeOpenCodeContextChunk(writer, model, usage, map[string]any{}, "tool_calls")
	_, _ = fmt.Fprint(writer, "data: [DONE]\n\n")
}

func writeOpenCodeContextText(writer http.ResponseWriter, stream bool, model, answer string) {
	if !stream {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{
			"id": "chatcmpl-kandev-context", "object": "chat.completion", "created": 1, "model": model,
			"choices": []any{map[string]any{
				"index": 0, "message": map[string]any{"role": "assistant", "content": answer},
				"finish_reason": "stop",
			}},
			"usage": contextUsageFinal.json(),
		})
		return
	}
	writer.Header().Set("Content-Type", "text/event-stream")
	writeOpenCodeContextChunk(writer, model, contextUsageFinal, map[string]any{
		"role": "assistant", "content": answer,
	}, nil)
	writeOpenCodeContextChunk(writer, model, contextUsageFinal, map[string]any{}, "stop")
	_, _ = fmt.Fprint(writer, "data: [DONE]\n\n")
}

func writeOpenCodeContextChunk(
	writer http.ResponseWriter, model string, usage openCodeContextUsage, delta map[string]any, finish any,
) {
	chunk := map[string]any{
		"id": "chatcmpl-kandev-context", "object": "chat.completion.chunk", "created": 1,
		"model": model, "choices": []any{map[string]any{
			"index": 0, "delta": delta, "finish_reason": finish,
		}}, "usage": usage.json(),
	}
	raw, _ := json.Marshal(chunk)
	_, _ = fmt.Fprintf(writer, "data: %s\n\n", raw)
}

func writeOpenCodeContextE2EConfig(t *testing.T, path, endpoint string) {
	t.Helper()
	writeOpenCodeConfigValue(t, path, map[string]any{
		"$schema":    "https://opencode.ai/config.json",
		"model":      "openai/gpt-4o-mini",
		"autoupdate": false,
		"permissions": []any{
			map[string]any{"action": "shell", "resource": "*", "effect": "allow"},
		},
		"providers": map[string]any{
			"openai": map[string]any{
				"package":  "@opencode/ai/providers/openai/chat",
				"settings": map[string]any{"baseURL": endpoint + "/v1"},
				"models": map[string]any{"gpt-4o-mini": map[string]any{
					"name":  "Context fixture",
					"limit": map[string]any{"context": openCodeContextModelLimit, "output": 32000},
				}},
			},
		},
	})
}

func startOpenCodeContextManager(
	t *testing.T,
	ctx context.Context,
	binary, version, workspace, home, root string,
	env []string,
) *process.Manager {
	t.Helper()
	provider := agents.NewOpenCodeACP()
	spec, err := provider.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		t.Fatalf("resolve OpenCode v2 command: %v", err)
	}
	command := binary + " " + strings.Join(spec.ACPArgs, " ")
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console", OutputPath: "stderr"})
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	cfg := &config.InstanceConfig{
		WorkDir:                    workspace,
		AgentCommand:               command,
		AgentArgs:                  config.ParseCommand(command),
		AgentEnv:                   env,
		AgentType:                  provider.ID(),
		Protocol:                   agent.ProtocolACP,
		RequiresProcessKill:        true,
		HomeDir:                    home,
		TaskID:                     "context-task",
		SessionID:                  "context-session",
		AgentBackgroundWorkEnabled: false,
		OpenCodePluginRuntime: &agentctltypes.OpenCodePluginRuntime{
			Family: "v2", Source: "managed", Version: version,
		},
		DurableJournalPath:        filepath.Join(root, "delivery.bbolt"),
		DeliveryStreamID:          "context-stream",
		DeliveryIncarnationID:     "context-incarnation",
		DeliveryHarnessGeneration: 1,
	}
	manager := process.NewManager(cfg, log)
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer stopCancel()
		_ = manager.Stop(stopCtx)
	})
	if err := manager.Start(ctx); err != nil {
		t.Fatalf("start OpenCode context manager: %v", err)
	}
	return manager
}

type openCodeContextJournalRecord struct {
	at    time.Time
	event adapter.AgentEvent
}

func readOpenCodeContextJournal(
	t *testing.T, deliveryJournal *journal.Journal, streamID string,
) []openCodeContextJournalRecord {
	t.Helper()
	events, _, err := deliveryJournal.Replay(context.Background(), streamID, 0, 1000)
	if errors.Is(err, journal.ErrStreamNotFound) {
		return nil
	}
	if err != nil {
		t.Fatalf("replay journal: %v", err)
	}
	records := make([]openCodeContextJournalRecord, 0, len(events))
	for _, event := range events {
		var payload adapter.AgentEvent
		if err := json.Unmarshal(event.Payload, &payload); err != nil {
			continue
		}
		records = append(records, openCodeContextJournalRecord{at: event.CreatedAt, event: payload})
	}
	return records
}

func pluginContextEvents(records []openCodeContextJournalRecord) []openCodeContextJournalRecord {
	var result []openCodeContextJournalRecord
	for _, record := range records {
		if record.event.Type == streams.EventTypeContextWindow && record.event.ContextWindowPlugin {
			result = append(result, record)
		}
	}
	return result
}

func nativeContextEvents(records []openCodeContextJournalRecord) []openCodeContextJournalRecord {
	var result []openCodeContextJournalRecord
	for _, record := range records {
		if record.event.Type == streams.EventTypeContextWindow && !record.event.ContextWindowPlugin {
			result = append(result, record)
		}
	}
	return result
}

func waitForOpenCodeContextRecords(
	t *testing.T,
	deliveryJournal *journal.Journal,
	streamID string,
	timeout time.Duration,
	predicate func([]openCodeContextJournalRecord) bool,
) []openCodeContextJournalRecord {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last []openCodeContextJournalRecord
	for time.Now().Before(deadline) {
		last = readOpenCodeContextJournal(t, deliveryJournal, streamID)
		if predicate(last) {
			return last
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for context journal state; records=%s", summarizeContextRecords(last))
	return last
}

func summarizeContextRecords(records []openCodeContextJournalRecord) string {
	parts := make([]string, 0, len(records))
	for _, record := range records {
		if record.event.Type == streams.EventTypeContextWindow {
			parts = append(parts, fmt.Sprintf("context{plugin=%t,size=%d,used=%d,at=%s}",
				record.event.ContextWindowPlugin, record.event.ContextWindowSize,
				record.event.ContextWindowUsed, record.at.Format(time.RFC3339Nano)))
			continue
		}
		parts = append(parts, fmt.Sprintf("%s{at=%s}", record.event.Type, record.at.Format(time.RFC3339Nano)))
	}
	return strings.Join(parts, ", ")
}

// TestOpenCodePluginContextWindow proves the complete agentctl path with the
// real OpenCode CLI and a deterministic local provider. It is opt-in because
// it installs the exact npm packages.
func TestOpenCodePluginContextWindow(t *testing.T) {
	requireOpenCodeRealE2EOptIn(t)
	minimum := commonopencodeplugin.MinimumContextWindowVersion
	managedDefault, err := agents.DefaultManagedNPMRuntimeVersion(managedruntime.OpenCodeV2Package)
	if err != nil {
		t.Fatalf("resolve managed OpenCode v2 default: %v", err)
	}
	versions := []string{minimum}
	if managedDefault != minimum {
		versions = append(versions, managedDefault)
	}
	for _, version := range versions {
		t.Run("v"+version, func(t *testing.T) {
			runOpenCodePluginContextWindow(t, version)
		})
	}
}

func runOpenCodePluginContextWindow(t *testing.T, version string) {
	binary := installPluginConformanceCLI(t, version)
	contextEligible := commonopencodeplugin.SupportsContextWindowVersion(version)
	provider := newOpenCodeContextProvider(t, !contextEligible)
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	home := filepath.Join(root, "home")
	configPath := filepath.Join(home, ".config", "opencode", "opencode.json")
	writeOpenCodeContextE2EConfig(t, configPath, provider.server.URL)
	env := isolatedOpenCodeE2EEnv(home, configPath, filepath.Join(root, "opencode.db"))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	manager := startOpenCodeContextManager(t, ctx, binary, version, workspace, home, root, env)
	adpt := manager.GetAdapter()
	if err := adpt.Initialize(ctx); err != nil {
		t.Fatalf("OpenCode initialize failed: %v", err)
	}
	if _, err := adpt.NewSession(ctx, nil); err != nil {
		t.Fatalf("OpenCode session/new failed: %v", err)
	}
	manager.SyncOpenCodePluginSession(adpt)
	if contextEligible {
		waitForOpenCodePluginReady(t, manager)
	} else if manager.OpenCodePluginReady() {
		t.Fatal("context-ineligible runtime unexpectedly prepared an active plugin host")
	}
	selectOpenCodeE2EModel(t, ctx, adpt, "openai/gpt-4o-mini")
	promptDone := make(chan error, 1)
	go func() {
		promptDone <- adpt.Prompt(ctx, "Run two harmless shell steps and answer.", nil, 1)
	}()

	deliveryJournal, err := manager.DeliveryJournal()
	if err != nil {
		t.Fatalf("delivery journal unavailable: %v", err)
	}
	streamID := manager.DeliveryStreamID()
	if !contextEligible {
		select {
		case promptErr := <-promptDone:
			if promptErr != nil {
				t.Fatalf("context-ineligible prompt failed: %v", promptErr)
			}
		case <-ctx.Done():
			t.Fatalf("context-ineligible prompt timed out; stderr: %v", manager.GetRecentStderr())
		}
		records := waitForOpenCodeContextRecords(t, deliveryJournal, streamID, 10*time.Second,
			func(records []openCodeContextJournalRecord) bool {
				return containsContextType(records, streams.EventTypeComplete)
			})
		if len(pluginContextEvents(records)) != 0 {
			t.Fatalf("context-ineligible runtime emitted plugin context observations: %s",
				summarizeContextRecords(records))
		}
		t.Logf("OpenCode %s (context ineligible) completed ordinary chat with no plugin context events", version)
		return
	}

	records := waitForOpenCodeContextRecords(t, deliveryJournal, streamID, 60*time.Second,
		func(records []openCodeContextJournalRecord) bool {
			return len(pluginContextEvents(records)) >= 1
		})
	firstPlugin := pluginContextEvents(records)[0]
	if firstPlugin.event.ContextWindowUsed != contextUsageStep1.Total ||
		firstPlugin.event.ContextWindowSize != openCodeContextModelLimit {
		t.Fatalf("first plugin sample = %+v, want used=%d size=%d; records=%s",
			firstPlugin.event, contextUsageStep1.Total, openCodeContextModelLimit,
			summarizeContextRecords(records))
	}
	if containsContextType(records, streams.EventTypeComplete) {
		t.Fatalf("turn completed before the first context sample: %s", summarizeContextRecords(records))
	}

	records = waitForOpenCodeContextRecords(t, deliveryJournal, streamID, 30*time.Second,
		func(records []openCodeContextJournalRecord) bool {
			return len(pluginContextEvents(records)) >= 2
		})
	plugins := pluginContextEvents(records)
	firstPlugin, secondPlugin := plugins[0], plugins[1]
	if secondPlugin.event.ContextWindowUsed != contextUsageStep2.Total ||
		secondPlugin.event.ContextWindowSize != openCodeContextModelLimit {
		t.Fatalf("second plugin sample = %+v, want used=%d size=%d; records=%s",
			secondPlugin.event, contextUsageStep2.Total, openCodeContextModelLimit,
			summarizeContextRecords(records))
	}
	if containsContextType(records, streams.EventTypeComplete) {
		t.Fatalf("turn completed while the second sample was pending: %s", summarizeContextRecords(records))
	}
	refreshDelay := secondPlugin.at.Sub(firstPlugin.at)
	if refreshDelay < 9*time.Second || refreshDelay > 11500*time.Millisecond {
		t.Fatalf("refresh delay = %s, want about 10s from first submission and not slid by input; records=%s",
			refreshDelay, summarizeContextRecords(records))
	}
	t.Logf("OpenCode %s first plugin sample at %s, refresh after %s (step2 response completed at %s)",
		version, firstPlugin.at.Format(time.RFC3339Nano), refreshDelay,
		provider.secondStepResponseTime().Format(time.RFC3339Nano))

	provider.releaseFinal()
	select {
	case promptErr := <-promptDone:
		if promptErr != nil {
			t.Fatalf("OpenCode context prompt failed: %v", promptErr)
		}
	case <-ctx.Done():
		t.Fatalf("OpenCode context prompt timed out; stderr: %v", manager.GetRecentStderr())
	}
	records = waitForOpenCodeContextRecords(t, deliveryJournal, streamID, 10*time.Second,
		func(records []openCodeContextJournalRecord) bool {
			return containsContextType(records, streams.EventTypeComplete)
		})
	if got := len(pluginContextEvents(records)); got != 2 {
		t.Fatalf("plugin context observations = %d, want 2; records=%s", got, summarizeContextRecords(records))
	}
	natives := nativeContextEvents(records)
	if len(natives) == 0 {
		t.Fatalf("no native final usage observation was committed; records=%s", summarizeContextRecords(records))
	}
	finalNative := natives[len(natives)-1]
	if finalNative.event.ContextWindowUsed != contextUsageFinal.Total ||
		finalNative.event.ContextWindowSize != openCodeContextModelLimit {
		t.Fatalf("final native usage = %+v, want used=%d size=%d; records=%s",
			finalNative.event, contextUsageFinal.Total, openCodeContextModelLimit,
			summarizeContextRecords(records))
	}
	secondIndex, nativeIndex, completeIndex := eventOrder(records, secondPlugin, finalNative)
	if secondIndex >= nativeIndex || nativeIndex >= completeIndex {
		t.Fatalf("ordered context events invalid; records=%s", summarizeContextRecords(records))
	}
	t.Logf("OpenCode %s committed ordered context trace: %s", version, summarizeContextRecords(records))
}

func containsContextType(records []openCodeContextJournalRecord, eventType string) bool {
	for _, record := range records {
		if record.event.Type == eventType {
			return true
		}
	}
	return false
}

func eventOrder(
	records []openCodeContextJournalRecord,
	second, finalNative openCodeContextJournalRecord,
) (int, int, int) {
	secondIndex, nativeIndex, completeIndex := -1, -1, -1
	for index, record := range records {
		if record.at.Equal(second.at) && record.event.Type == streams.EventTypeContextWindow &&
			record.event.ContextWindowPlugin && record.event.ContextWindowUsed == second.event.ContextWindowUsed {
			secondIndex = index
		}
		if record.at.Equal(finalNative.at) && record.event.Type == streams.EventTypeContextWindow &&
			!record.event.ContextWindowPlugin {
			nativeIndex = index
		}
		if record.event.Type == streams.EventTypeComplete {
			completeIndex = index
		}
	}
	return secondIndex, nativeIndex, completeIndex
}
