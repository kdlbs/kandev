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
	"os/exec"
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

// TestOpenCodePluginPackagedShellOutcome proves the complete agentctl path with
// the real OpenCode CLI at the supported minimum and the managed default:
// automatic plugin supply, native subscription, ACP launch claim, private
// callback, commit-before-ack, and one journaled workload observation. It is
// opt-in because it installs the exact packages.
func TestOpenCodePluginPackagedShellOutcome(t *testing.T) {
	requireOpenCodeRealE2EOptIn(t)
	minimum := commonopencodeplugin.MinimumRuntimeVersion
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
			runOpenCodePluginPackagedShellOutcome(t, version)
		})
	}
}

func runOpenCodePluginPackagedShellOutcome(t *testing.T, version string) {
	binary := installPluginConformanceCLI(t, version)
	provider := newOpenCodeShellOutcomeProvider(t)
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	home := filepath.Join(root, "home")
	configPath := filepath.Join(home, ".config", "opencode", "opencode.json")
	writeOpenCodeV2BuiltinE2EConfig(t, configPath, provider.server.URL)
	env := isolatedOpenCodeE2EEnv(home, configPath, filepath.Join(root, "opencode.db"))

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	manager := startOpenCodePluginManager(t, ctx, binary, version, workspace, home, root, env)
	adpt := manager.GetAdapter()
	if err := adpt.Initialize(ctx); err != nil {
		t.Fatalf("OpenCode v2 initialize failed: %v", err)
	}
	if _, err := adpt.NewSession(ctx, nil); err != nil {
		t.Fatalf("OpenCode v2 session/new failed: %v", err)
	}
	selectOpenCodeE2EModel(t, ctx, adpt, "openai/gpt-4o-mini")
	if err := adpt.Prompt(ctx, "Run the packaged background command.", nil, 1); err != nil {
		t.Fatalf("OpenCode v2 prompt failed: %v", err)
	}

	deliveryJournal, err := manager.DeliveryJournal()
	if err != nil {
		t.Fatalf("delivery journal unavailable: %v", err)
	}
	event, found := waitForPluginJournalEvent(t, deliveryJournal, manager.DeliveryStreamID())
	if !found {
		t.Fatalf("no plugin background-work observation was committed; stderr: %v", manager.GetRecentStderr())
	}
	if event.Type != streams.EventTypeBackgroundWorkUpdated || event.BackgroundWork == nil {
		t.Fatalf("journal event = %#v, want background work", event)
	}
	work := event.BackgroundWork
	if work.State != streams.RunStateFailed || work.ExitCode == nil || *work.ExitCode != 3 {
		t.Fatalf("workload = %#v, want failed exit 3", work)
	}
	if work.SourceCallID == "" || work.Title == "" {
		t.Fatalf("workload lost its launch association: %#v", work)
	}
	if work.Capabilities.Output != "none" || len(work.Capabilities.Actions) != 0 {
		t.Fatalf("workload invented capabilities: %#v", work.Capabilities)
	}
}

type openCodeShellOutcomeProvider struct {
	server   *httptest.Server
	mu       sync.Mutex
	requests int
}

func newOpenCodeShellOutcomeProvider(t *testing.T) *openCodeShellOutcomeProvider {
	t.Helper()
	provider := &openCodeShellOutcomeProvider{}
	provider.server = httptest.NewServer(http.HandlerFunc(provider.handle))
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *openCodeShellOutcomeProvider) handle(writer http.ResponseWriter, request *http.Request) {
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
	p.mu.Lock()
	p.requests++
	p.mu.Unlock()
	var payload struct {
		Stream bool   `json:"stream"`
		Model  string `json:"model"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(writer, "invalid chat request", http.StatusBadRequest)
		return
	}
	hasToolResult := bytes.Contains(body, []byte(`"role":"tool"`))
	if !hasToolResult {
		writeOpenCodeToolCall(writer, payload.Stream, payload.Model)
		return
	}
	writeOpenAIStream(writer, "ok", payload.Model)
}

func writeOpenCodeToolCall(writer http.ResponseWriter, stream bool, model string) {
	arguments := `{"command":"sleep 1; exit 3","background":true}`
	if stream {
		writer.Header().Set("Content-Type", "text/event-stream")
		chunk := map[string]any{
			"id": "chatcmpl-kandev-plugin", "object": "chat.completion.chunk", "created": 1, "model": model,
			"choices": []any{map[string]any{
				"index": 0,
				"delta": map[string]any{
					"role": "assistant",
					"tool_calls": []any{map[string]any{
						"index": 0, "id": "call-plugin-shell", "type": "function",
						"function": map[string]any{"name": "shell", "arguments": arguments},
					}},
				},
				"finish_reason": nil,
			}},
		}
		raw, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(writer, "data: %s\n\n", raw)
		_, _ = fmt.Fprint(writer, `data: {"id":"chatcmpl-kandev-plugin","object":"chat.completion.chunk","created":1,"model":"`+model+`","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`+"\n\n")
		_, _ = fmt.Fprint(writer, "data: [DONE]\n\n")
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"id": "chatcmpl-kandev-plugin", "object": "chat.completion", "created": 1, "model": model,
		"choices": []any{map[string]any{
			"index": 0,
			"message": map[string]any{
				"role": "assistant", "content": nil,
				"tool_calls": []any{map[string]any{
					"id": "call-plugin-shell", "type": "function",
					"function": map[string]any{"name": "shell", "arguments": arguments},
				}},
			},
			"finish_reason": "tool_calls",
		}},
		"usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
	})
}

// installPluginConformanceCLI installs one package version proved by the
// packaged conformance harness. Callers select the supported minimum and the
// managed default independently of the repository's current default.
func installPluginConformanceCLI(t *testing.T, version string) string {
	t.Helper()
	root := t.TempDir()
	packageSpec := "@opencode/cli@" + version
	cmd := exec.Command("npm", "install", "--prefix", root, "--no-audit", "--no-fund", packageSpec)
	cmd.Env = isolatedOpenCodeE2EEnv(filepath.Join(root, "home"), "", "")
	if output, err := cmd.CombinedOutput(); err != nil {
		_ = output
		t.Fatalf("npm could not install %s: %v", packageSpec, err)
	}
	binary := filepath.Join(root, "node_modules", ".bin", "opencode")
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("installed package did not provide opencode: %v", err)
	}
	return binary
}

func startOpenCodePluginManager(
	t *testing.T,
	ctx context.Context,
	binary, version, workspace, home, root string,
	env []string,
) *process.Manager {
	t.Helper()
	return startOpenCodePluginManagerLogging(t, ctx, binary, version, workspace, home, root, env, "")
}

func startOpenCodePluginManagerLogging(
	t *testing.T,
	ctx context.Context,
	binary, version, workspace, home, root string,
	env []string,
	logPath string,
) *process.Manager {
	t.Helper()
	provider := agents.NewOpenCodeACP()
	spec, err := provider.ManagedNPMRuntimeForFamily(managedruntime.OpenCodeFamilyV2)
	if err != nil {
		t.Fatalf("resolve OpenCode v2 command: %v", err)
	}
	command := binary + " " + strings.Join(spec.ACPArgs, " ")
	logging := logger.LoggingConfig{Level: "error", Format: "console", OutputPath: "stderr"}
	if logPath != "" {
		logging = logger.LoggingConfig{Level: "info", Format: "json", OutputPath: logPath}
	}
	log, err := logger.NewLogger(logging)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	journalPath := filepath.Join(root, "delivery.bbolt")
	cfg := &config.InstanceConfig{
		WorkDir:                    workspace,
		AgentCommand:               command,
		AgentArgs:                  config.ParseCommand(command),
		AgentEnv:                   env,
		AgentType:                  provider.ID(),
		Protocol:                   agent.ProtocolACP,
		RequiresProcessKill:        true,
		HomeDir:                    home,
		TaskID:                     "plugin-task",
		SessionID:                  "plugin-session",
		AgentBackgroundWorkEnabled: true,
		OpenCodePluginRuntime: &agentctltypes.OpenCodePluginRuntime{
			Family: "v2", Source: "managed", Version: version,
		},
		DurableJournalPath:        journalPath,
		DeliveryStreamID:          "plugin-stream",
		DeliveryIncarnationID:     "plugin-incarnation",
		DeliveryHarnessGeneration: 1,
	}
	manager := process.NewManager(cfg, log)
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer stopCancel()
		_ = manager.Stop(stopCtx)
	})
	if err := manager.Start(ctx); err != nil {
		t.Fatalf("start OpenCode plugin manager: %v", err)
	}
	return manager
}

func waitForPluginJournalEvent(t *testing.T, deliveryJournal *journal.Journal, streamID string) (adapter.AgentEvent, bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		events, _, err := deliveryJournal.Replay(context.Background(), streamID, 0, 1000)
		if errors.Is(err, journal.ErrStreamNotFound) {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if err != nil {
			t.Fatalf("replay journal: %v", err)
		}
		for _, event := range events {
			var payload adapter.AgentEvent
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				continue
			}
			if payload.Type == streams.EventTypeBackgroundWorkUpdated && payload.BackgroundWork != nil &&
				payload.BackgroundWork.State == streams.RunStateFailed {
				return payload, true
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return adapter.AgentEvent{}, false
}

const openCodeScheduledE2EVersion = "2.5.1"

// TestOpenCodePluginScheduledTurn installs the verified OpenCode 2.5.1 CLI,
// forces the ACP v2 candidate through its v1 fallback, then creates one
// isolated one-shot native automation after the originating prompt returns.
// It proves that the packaged plugin rebinds to the replacement launch lease
// and commits one ordered automatic turn with its tool and assistant output.
func TestOpenCodePluginScheduledTurn(t *testing.T) {
	requireOpenCodeRealE2EOptIn(t)
	binary := installPluginConformanceCLI(t, openCodeScheduledE2EVersion)
	provider := newOpenCodeScheduledProvider(t)
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	home := filepath.Join(root, "home")
	driverDir := filepath.Join(root, "scheduled-driver")
	driverLog := filepath.Join(root, "scheduled-driver.jsonl")
	writeOpenCodeScheduledDriverPlugin(t, driverDir)
	configPath := filepath.Join(home, ".config", "opencode", "opencode.json")
	writeOpenCodeScheduledE2EConfig(t, configPath, provider.server.URL, driverDir, driverLog)
	env := isolatedOpenCodeE2EEnv(home, configPath, filepath.Join(root, "opencode.db"))

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	manager, initialGeneration := startOpenCodeScheduledManager(
		t, ctx, binary, openCodeScheduledE2EVersion, workspace, home, root, env,
	)
	adpt := manager.GetAdapter()
	replacement, generation, err := manager.InitializeAdapter(ctx, adpt, initialGeneration)
	if err != nil {
		t.Fatalf("OpenCode 2.5.1 initialize/fallback failed: %v", err)
	}
	if manager.ACPProtocolVersion() != 1 {
		t.Fatalf("OpenCode 2.5.1 selected ACP version = %d, want v1 fallback", manager.ACPProtocolVersion())
	}
	if generation <= initialGeneration || replacement == adpt {
		t.Fatalf("fresh v1 launch was not started (generation %d -> %d)", initialGeneration, generation)
	}
	adpt = replacement
	if _, err := adpt.NewSession(ctx, nil); err != nil {
		t.Fatalf("OpenCode 2.5.1 session/new failed: %v", err)
	}
	manager.SyncOpenCodePluginSession(adpt)
	waitForOpenCodePluginReady(t, manager)
	selectOpenCodeE2EModel(t, ctx, adpt, "openai/gpt-4o-mini")
	if err := adpt.Prompt(ctx, "Finish the original turn now.", nil, 1); err != nil {
		t.Fatalf("OpenCode 2.5.1 prompt failed: %v", err)
	}

	deliveryJournal, err := manager.DeliveryJournal()
	if err != nil {
		t.Fatalf("delivery journal unavailable: %v", err)
	}
	scheduled, found := waitForScheduledJournalEvents(
		t, deliveryJournal, manager.DeliveryStreamID(), driverLog,
	)
	if !found {
		t.Fatalf("no scheduled turn reached the journal; stderr: %v", manager.GetRecentStderr())
	}
	assertScheduledJournalTurn(t, scheduled)
}

type openCodeScheduledProvider struct {
	server *httptest.Server
	mu     sync.Mutex
	count  int
}

func newOpenCodeScheduledProvider(t *testing.T) *openCodeScheduledProvider {
	t.Helper()
	provider := &openCodeScheduledProvider{}
	provider.server = httptest.NewServer(http.HandlerFunc(provider.handle))
	t.Cleanup(provider.server.Close)
	return provider
}

func (p *openCodeScheduledProvider) handle(writer http.ResponseWriter, request *http.Request) {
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
	p.mu.Lock()
	p.count++
	p.mu.Unlock()
	var payload struct {
		Stream bool   `json:"stream"`
		Model  string `json:"model"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		http.Error(writer, "invalid chat request", http.StatusBadRequest)
		return
	}
	if bytes.Contains(body, []byte(`"role":"tool"`)) {
		writeOpenCodePlainAnswer(writer, payload.Stream, payload.Model, "Scheduled final answer.")
		return
	}
	if bytes.Contains(body, []byte("scheduled check")) {
		writeOpenCodeScheduledToolCall(writer, payload.Stream, payload.Model)
		return
	}
	writeOpenCodePlainAnswer(writer, payload.Stream, payload.Model, "Original turn finished.")
}

func writeOpenCodePlainAnswer(writer http.ResponseWriter, stream bool, model, answer string) {
	if stream {
		writeOpenAIStream(writer, answer, model)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"id": "chatcmpl-kandev-scheduled", "object": "chat.completion", "created": 1, "model": model,
		"choices": []any{map[string]any{
			"index": 0, "message": map[string]any{"role": "assistant", "content": answer},
			"finish_reason": "stop",
		}},
		"usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
	})
}

func writeOpenCodeScheduledToolCall(writer http.ResponseWriter, stream bool, model string) {
	arguments := `{"command":"echo scheduled-e2e"}`
	if stream {
		writer.Header().Set("Content-Type", "text/event-stream")
		chunk := map[string]any{
			"id": "chatcmpl-kandev-scheduled", "object": "chat.completion.chunk", "created": 1, "model": model,
			"choices": []any{map[string]any{
				"index": 0,
				"delta": map[string]any{
					"role": "assistant",
					"tool_calls": []any{map[string]any{
						"index": 0, "id": "call-scheduled-shell", "type": "function",
						"function": map[string]any{"name": "shell", "arguments": arguments},
					}},
				},
				"finish_reason": nil,
			}},
		}
		raw, _ := json.Marshal(chunk)
		_, _ = fmt.Fprintf(writer, "data: %s\n\n", raw)
		_, _ = fmt.Fprint(writer, `data: {"id":"chatcmpl-kandev-scheduled","object":"chat.completion.chunk","created":1,"model":"`+model+`","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`+"\n\n")
		_, _ = fmt.Fprint(writer, "data: [DONE]\n\n")
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(map[string]any{
		"id": "chatcmpl-kandev-scheduled", "object": "chat.completion", "created": 1, "model": model,
		"choices": []any{map[string]any{
			"index": 0,
			"message": map[string]any{
				"role": "assistant", "content": nil,
				"tool_calls": []any{map[string]any{
					"id": "call-scheduled-shell", "type": "function",
					"function": map[string]any{"name": "shell", "arguments": arguments},
				}},
			},
			"finish_reason": "tool_calls",
		}},
		"usage": map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
	})
}

func writeOpenCodeScheduledDriverPlugin(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create scheduled driver plugin dir: %v", err)
	}
	manifest := `{"name":"kandev-scheduled-e2e-driver","version":"0.0.1","type":"module","exports":"./index.mjs"}`
	plugin := `import { appendFileSync } from "node:fs";
export default {
  id: "kandev-scheduled-e2e-driver",
  async setup(ctx) {
    const logFile = ctx.options?.logFile;
    const log = (value) => {
      if (logFile) appendFileSync(logFile, JSON.stringify(value) + "\n");
    };
    const controller = new AbortController();
    let sessionID = "";
    let fired = false;
    (async () => {
      try {
        const types = ["session.created", "session.execution.succeeded", "session.execution.failed"];
        for await (const event of ctx.event.subscribe({ types, signal: controller.signal })) {
          if (event.type === "session.created") {
            sessionID = event.data?.sessionID || sessionID;
            continue;
          }
          if (event.type !== "session.execution.succeeded" || fired) continue;
          const target = event.data?.sessionID || sessionID;
          if (!target) continue;
          fired = true;
          log({ creating: target });
          const created = await ctx.experimental.automation.create({
            sessionID: target,
            name: "kandev-scheduled-e2e",
            trigger: { type: "at", at: "in 2 seconds" },
            action: {
              type: "prompt",
              prompt: "Run the harmless scheduled check.",
              to: { session: target },
            },
          });
          log({ created: created?.id || null });
        }
      } catch (error) {
        log({ error: String(error) });
      }
    })();
    return async () => controller.abort();
  },
};
`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("write scheduled driver manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.mjs"), []byte(plugin), 0o600); err != nil {
		t.Fatalf("write scheduled driver plugin: %v", err)
	}
}

func writeOpenCodeScheduledE2EConfig(t *testing.T, path, endpoint, driverDir, driverLog string) {
	t.Helper()
	value := map[string]any{
		"$schema":    "https://opencode.ai/config.json",
		"model":      "openai/gpt-4o-mini",
		"autoupdate": false,
		"permissions": []any{
			map[string]any{"action": "shell", "resource": "*", "effect": "allow"},
		},
		"plugins": []any{
			map[string]any{"package": driverDir, "options": map[string]any{"logFile": driverLog}},
		},
		"providers": map[string]any{
			"openai": map[string]any{
				"package":  "@opencode/ai/providers/openai/chat",
				"settings": map[string]any{"baseURL": endpoint + "/v1"},
				"models": map[string]any{"gpt-4o-mini": map[string]any{
					"name": "Scheduled fixture", "limit": map[string]any{"context": 200000, "output": 32000},
				}},
			},
		},
	}
	writeOpenCodeConfigValue(t, path, value)
}

func startOpenCodeScheduledManager(
	t *testing.T,
	ctx context.Context,
	binary, version, workspace, home, root string,
	env []string,
) (*process.Manager, uint64) {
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
		TaskID:                     "plugin-task",
		SessionID:                  "plugin-session",
		PreferACPV2:                true,
		AgentBackgroundWorkEnabled: true,
		OpenCodePluginRuntime: &agentctltypes.OpenCodePluginRuntime{
			Family: "v2", Source: "managed", Version: version,
		},
		DurableJournalPath:        filepath.Join(root, "delivery.bbolt"),
		DeliveryStreamID:          "plugin-stream",
		DeliveryIncarnationID:     "plugin-incarnation",
		DeliveryHarnessGeneration: 1,
	}
	manager := process.NewManager(cfg, log)
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer stopCancel()
		_ = manager.Stop(stopCtx)
	})
	generation, err := manager.StartWithGeneration(ctx)
	if err != nil {
		t.Fatalf("start OpenCode scheduled manager: %v", err)
	}
	return manager, generation
}

func waitForOpenCodePluginReady(t *testing.T, manager *process.Manager) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if manager.OpenCodePluginReady() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("OpenCode plugin did not become ready after ACP fallback; stderr: %v", manager.GetRecentStderr())
}

func waitForScheduledJournalEvents(
	t *testing.T, deliveryJournal *journal.Journal, streamID, driverLog string,
) ([]adapter.AgentEvent, bool) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		events, _, err := deliveryJournal.Replay(context.Background(), streamID, 0, 1000)
		if err != nil {
			t.Fatalf("replay journal: %v", err)
		}
		var scheduled []adapter.AgentEvent
		completed := false
		for _, event := range events {
			var payload adapter.AgentEvent
			if err := json.Unmarshal(event.Payload, &payload); err != nil {
				continue
			}
			if streams.IsOpencodeScheduledTurnData(payload.Data) {
				scheduled = append(scheduled, payload)
				if payload.Type == streams.EventTypeComplete {
					completed = true
				}
			}
		}
		if completed {
			return scheduled, true
		}
		time.Sleep(150 * time.Millisecond)
	}
	if body, err := os.ReadFile(driverLog); err == nil {
		t.Logf("scheduled driver log: %s", body)
	}
	return nil, false
}

func assertScheduledJournalTurn(t *testing.T, events []adapter.AgentEvent) {
	t.Helper()
	starts, completes := 0, 0
	var text strings.Builder
	hasToolStart, hasToolComplete := false, false
	for _, event := range events {
		switch event.Type {
		case streams.EventTypeTurnStarted:
			starts++
		case streams.EventTypeMessageChunk:
			text.WriteString(event.Text)
		case streams.EventTypeToolCall:
			hasToolStart = event.ToolCallID != "" && event.ToolName == "shell"
		case streams.EventTypeToolUpdate:
			hasToolComplete = event.ToolCallID != "" && event.ToolStatus == "completed"
		case streams.EventTypeComplete:
			completes++
			if event.Data["stop_reason"] != "end_turn" {
				t.Fatalf("scheduled complete stop_reason = %#v", event.Data["stop_reason"])
			}
		}
	}
	if starts != 1 || completes != 1 {
		t.Fatalf("scheduled journal starts=%d completes=%d, events=%d", starts, completes, len(events))
	}
	if !hasToolStart || !hasToolComplete {
		t.Fatalf("scheduled journal missing one ordered tool lifecycle: %#v", events)
	}
	if !strings.Contains(text.String(), "Scheduled final answer.") {
		t.Fatalf("scheduled assistant text = %q", text.String())
	}
}
