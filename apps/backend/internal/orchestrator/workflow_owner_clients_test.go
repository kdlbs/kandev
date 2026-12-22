package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/agent/proctree"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	agenttypes "github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/common/acpprovider"
	"github.com/kandev/kandev/internal/common/logger"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	"github.com/kandev/kandev/pkg/agent"
	ws "github.com/kandev/kandev/pkg/websocket"
	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"go.uber.org/zap"
)

const codexACPTestVersion = "2.14.1"

func TestWorkflowOwnerClients(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	for _, runtime := range []workflowOwnerRuntime{
		{name: "codex-acp", command: "npx"},
		{name: "opencode-acp", command: "opencode"},
	} {
		t.Run(runtime.name+"/owner", func(t *testing.T) {
			t.Logf("managed client versions: %s", workflowOwnerRuntimeVersion(t, runtime))
			runWorkflowOwnerClient(t, runtime, true)
		})
		t.Run(runtime.name+"/peer", func(t *testing.T) {
			runWorkflowOwnerClient(t, runtime, false)
		})
	}
}

type workflowOwnerRuntime struct {
	name    string
	command string
}

type workflowOwnerClientCall struct {
	SessionID string
	TurnID    string
	Summary   string
	Accepted  bool
}

type workflowOwnerClientBackend struct {
	mu             sync.Mutex
	ownerSessionID string
	currentTurnID  string
	calls          []workflowOwnerClientCall
}

func (b *workflowOwnerClientBackend) SetCurrentTurn(turnID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.currentTurnID = turnID
}

func (b *workflowOwnerClientBackend) Calls() []workflowOwnerClientCall {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]workflowOwnerClientCall(nil), b.calls...)
}

func (b *workflowOwnerClientBackend) RequestPayload(
	_ context.Context,
	action string,
	payload, result any,
) error {
	if action != ws.ActionMCPStepComplete {
		return fmt.Errorf("unexpected MCP action %q", action)
	}
	values, ok := payload.(map[string]any)
	if !ok {
		return errors.New("step completion payload has an unexpected shape")
	}
	call := workflowOwnerClientCall{
		SessionID: stringValue(values["session_id"]),
		TurnID:    stringValue(values["workflow_invocation_id"]),
		Summary:   stringValue(values["summary"]),
	}
	b.mu.Lock()
	call.Accepted = call.SessionID == b.ownerSessionID && call.TurnID == b.currentTurnID
	b.calls = append(b.calls, call)
	b.mu.Unlock()
	if !call.Accepted {
		return errors.New("completion source is not the committed owner turn")
	}
	response, ok := result.(*map[string]any)
	if !ok {
		return errors.New("step completion result has an unexpected shape")
	}
	*response = map[string]any{"signal_id": call.TurnID, "outcome": "pending"}
	return nil
}

func runWorkflowOwnerClient(t *testing.T, runtime workflowOwnerRuntime, owner bool) {
	t.Helper()
	model := newWorkflowOwnerModel()
	modelServer := httptest.NewServer(model)
	t.Cleanup(modelServer.Close)

	sessionID := "session-peer"
	ownerSessionID := "session-owner"
	currentTurnID := "turn-owner"
	if owner {
		sessionID = ownerSessionID
		currentTurnID = "turn-initial"
	}
	backend := &workflowOwnerClientBackend{ownerSessionID: ownerSessionID, currentTurnID: currentTurnID}
	mcpLog := newWorkflowOwnerClientLogger(t)
	mcp := mcpserver.New(backend, sessionID, "task-owner", 0, mcpLog, "", false, mcpserver.ModeTask)
	probe := &workflowOwnerMCPProbe{}
	router := gin.New()
	router.Use(probe.middleware)
	mcp.RegisterRoutes(router)
	mcpHTTP := httptest.NewServer(router)
	t.Cleanup(mcpHTTP.Close)
	t.Cleanup(func() {
		if closeErr := mcp.Close(context.Background()); closeErr != nil {
			t.Errorf("close MCP server: %v", closeErr)
		}
	})

	firstEndpoint := workflowOwnerMCPURL(t, mcpHTTP.URL, mcp, "turn-initial")
	adapterClient := startWorkflowOwnerAdapter(t, runtime, modelServer.URL)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()

	nativeSessionID, err := adapterClient.NewSession(ctx, []agenttypes.McpServer{{
		Name: "kandev", Type: "http", URL: firstEndpoint,
	}})
	if err != nil {
		t.Fatalf("create managed %s session: %v", runtime.name, err)
	}
	if nativeSessionID == "" {
		t.Fatal("managed client returned an empty native conversation ID")
	}
	if err := adapterClient.Prompt(ctx, "Call step_complete_kandev for the first owner turn.", nil, 1); err != nil {
		t.Fatalf("prompt managed %s client: %v", runtime.name, err)
	}
	if model.RequestCount() == 0 {
		t.Fatalf("managed %s prompt did not reach the isolated deterministic endpoint", runtime.name)
	}
	if countWorkflowOwnerMCPMethod(probe.Methods(), "tools/list") == 0 {
		t.Fatalf("managed %s client did not discover tools through MCP: %v", runtime.name, probe.Methods())
	}
	firstClient := workflowOwnerStaleMCPClient(t, firstEndpoint)

	if !owner {
		result, latency, callErr := callWorkflowOwnerCompletion(ctx, firstClient, "peer attempt")
		if callErr != nil {
			t.Fatalf("call completion through peer MCP client: %v", callErr)
		}
		calls := backend.Calls()
		if result == nil || !result.IsError || len(calls) != 1 || calls[0].Accepted || calls[0].SessionID != sessionID || calls[0].TurnID != "turn-initial" {
			t.Fatalf("peer completion result=%+v calls=%+v, want one rejected call bound to its session and turn", result, calls)
		}
		t.Logf("managed client peer call: MCP attachment acknowledged, rejected handler readback=%+v, latency=%s", calls[0], latency)
		return
	}

	initialResult, initialLatency, err := callWorkflowOwnerCompletion(ctx, firstClient, "initial owner turn")
	if err != nil {
		t.Fatalf("call initial owner completion: %v", err)
	}
	if initialResult == nil || initialResult.IsError {
		t.Fatalf("initial owner completion result = %+v, want accepted handler response", initialResult)
	}
	secondEndpoint := workflowOwnerMCPURL(t, mcpHTTP.URL, mcp, "turn-resumed")
	backend.SetCurrentTurn("turn-resumed")
	if err := adapterClient.LoadSession(ctx, nativeSessionID, []agenttypes.McpServer{{
		Name: "kandev", Type: "http", URL: secondEndpoint,
	}}); err != nil {
		t.Fatalf("resume managed %s conversation: %v", runtime.name, err)
	}
	if adapterClient.GetSessionID() != nativeSessionID {
		t.Fatalf("resume replaced native conversation %q with %q", nativeSessionID, adapterClient.GetSessionID())
	}

	staleResult, staleLatency, err := callWorkflowOwnerCompletion(ctx, firstClient, "late stale connection")
	if err != nil {
		t.Fatalf("call completion through stale MCP connection: %v", err)
	}
	if staleResult == nil || !staleResult.IsError {
		t.Fatalf("stale MCP connection result = %+v, want owner rejection", staleResult)
	}
	if err := adapterClient.Prompt(ctx, "Call step_complete_kandev for the resumed owner turn.", nil, 2); err != nil {
		t.Fatalf("prompt resumed managed %s client: %v", runtime.name, err)
	}
	if model.RequestCount() < 2 {
		t.Fatalf("resumed managed %s prompt did not reach the deterministic endpoint", runtime.name)
	}
	resumedClient := workflowOwnerStaleMCPClient(t, secondEndpoint)
	resumedResult, resumedLatency, err := callWorkflowOwnerCompletion(ctx, resumedClient, "resumed owner turn")
	if err != nil {
		t.Fatalf("call resumed owner completion: %v", err)
	}
	if resumedResult == nil || resumedResult.IsError {
		t.Fatalf("resumed owner completion result = %+v, want accepted handler response", resumedResult)
	}

	calls := backend.Calls()
	if len(calls) != 3 {
		t.Fatalf("owner completion calls = %+v, MCP methods=%v; want initial, stale, and resumed calls", calls, probe.Methods())
	}
	if !calls[0].Accepted || calls[0].TurnID != "turn-initial" {
		t.Fatalf("initial owner call = %+v, want accepted initial turn", calls[0])
	}
	if calls[1].Accepted || calls[1].TurnID != "turn-initial" {
		t.Fatalf("stale owner call = %+v, want rejected original turn", calls[1])
	}
	if !calls[2].Accepted || calls[2].TurnID != "turn-resumed" {
		t.Fatalf("resumed owner call = %+v, want accepted resumed turn", calls[2])
	}
	if countWorkflowOwnerMCPMethod(probe.Methods(), "tools/list") < 2 {
		t.Fatalf("runtime MCP attachment was not acknowledged after native resume: %v", probe.Methods())
	}
	t.Logf("managed client owner journey: native conversation retained, MCP methods=%v, model requests=%d, accepted initial/resumed readbacks=%+v/%+v, latencies=%s/%s/%s", probe.Methods(), model.RequestCount(), calls[0], calls[2], initialLatency, staleLatency, resumedLatency)
}

func callWorkflowOwnerCompletion(
	ctx context.Context,
	client *mcpclient.Client,
	summary string,
) (*mcplib.CallToolResult, time.Duration, error) {
	started := time.Now()
	result, err := client.CallTool(ctx, mcplib.CallToolRequest{Params: mcplib.CallToolParams{
		Name: "step_complete_kandev", Arguments: map[string]any{"summary": summary},
	}})
	return result, time.Since(started), err
}

func countWorkflowOwnerMCPMethod(methods []string, target string) int {
	count := 0
	for _, method := range methods {
		if method == target {
			count++
		}
	}
	return count
}

func startWorkflowOwnerAdapter(t *testing.T, runtime workflowOwnerRuntime, modelURL string) adapter.AgentAdapter {
	t.Helper()
	workDir := t.TempDir()
	config := &adapter.Config{WorkDir: workDir, AgentID: runtime.name, AgentName: runtime.name}
	if runtime.name == "codex-acp" {
		config.ProviderGatewayAuth = ptr(acpprovider.BuildGatewayAuth("gateway", "Kandev local test", modelURL+"/v1", "workflow-owner-test"))
	}
	protocolAdapter, err := adapter.NewAdapter(agent.ProtocolACP, config, newWorkflowOwnerClientLogger(t))
	if err != nil {
		t.Fatalf("create %s adapter: %v", runtime.name, err)
	}
	childEnv := workflowOwnerEnvironment(t, workDir)
	if runtime.name == "opencode-acp" {
		if err := writeWorkflowOwnerOpenCodeConfig(workDir, modelURL); err != nil {
			t.Fatalf("write isolated OpenCode config: %v", err)
		}
		childEnv = append(childEnv, "OPENCODE_CONFIG="+filepath.Join(workDir, "opencode.json"))
		childEnv = append(childEnv, "OPENCODE_CONFIG_DIR="+filepath.Join(workDir, "config"))
		childEnv = append(childEnv, "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_TELEMETRY=1")
	}
	prepared, err := protocolAdapter.PrepareEnvironment()
	if err != nil {
		t.Fatalf("prepare %s environment: %v", runtime.name, err)
	}
	childEnv = mergeWorkflowOwnerEnvironment(childEnv, prepared)
	command, args := workflowOwnerCommand(runtime)
	if runtime.name == "codex-acp" {
		childEnv = append(childEnv, "NPM_CONFIG_OFFLINE=true", "NPM_CONFIG_UPDATE_NOTIFIER=false")
	}
	commandContext, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(commandContext, command, args...)
	cmd.Dir = workDir
	cmd.Env = childEnv
	cmd.Stderr = io.Discard
	proctree.Prepare(cmd)
	if err := os.MkdirAll(filepath.Join(workDir, "codex-home"), 0o700); err != nil {
		cancel()
		t.Fatalf("create isolated Codex home: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(workDir, "config"), 0o700); err != nil {
		cancel()
		t.Fatalf("create isolated OpenCode config directory: %v", err)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		t.Fatalf("open %s stdin: %v", runtime.name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatalf("open %s stdout: %v", runtime.name, err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start locally installed %s runtime: %v", runtime.name, err)
	}
	processTree, err := proctree.Capture(cmd)
	if err != nil {
		_ = cmd.Process.Kill()
		cancel()
		t.Fatalf("contain locally installed %s runtime: %v", runtime.name, err)
	}
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = protocolAdapter.Close()
		processTree.Kill(cmd)
		cancel()
		select {
		case <-waited:
		case <-time.After(5 * time.Second):
			t.Errorf("%s runtime did not stop after the test", runtime.name)
		}
	})
	if err := protocolAdapter.Connect(stdin, stdout); err != nil {
		t.Fatalf("connect %s ACP adapter: %v", runtime.name, err)
	}
	protocolAdapter.SetPermissionHandler(func(_ context.Context, request *agenttypes.PermissionRequest) (*agenttypes.PermissionResponse, error) {
		for _, option := range request.Options {
			if string(option.Kind) == "allow_once" {
				return &agenttypes.PermissionResponse{OptionID: option.OptionID}, nil
			}
		}
		return nil, errors.New("managed runtime did not offer an allow-once option")
	})
	initializeContext, initializeCancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer initializeCancel()
	if err := protocolAdapter.Initialize(initializeContext); err != nil {
		t.Fatalf("initialize locally installed %s runtime: %v", runtime.name, err)
	}
	return protocolAdapter
}

func newWorkflowOwnerClientLogger(t *testing.T) *logger.Logger {
	t.Helper()
	result, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("create test logger: %v", err)
	}
	return result
}

func workflowOwnerCommand(runtime workflowOwnerRuntime) (string, []string) {
	if runtime.name == "codex-acp" {
		return "npx", []string{"--offline", "--yes", "--package", "@agentclientprotocol/codex-acp@" + codexACPTestVersion, "codex-acp"}
	}
	return runtime.command, []string{"acp"}
}

func workflowOwnerRuntimeVersion(t *testing.T, runtime workflowOwnerRuntime) string {
	t.Helper()
	var command *exec.Cmd
	if runtime.name == "codex-acp" {
		command = exec.Command("npx", "--silent", "--offline", "--yes", "--package", "@agentclientprotocol/codex-acp@"+codexACPTestVersion, "codex-acp", "--version")
		command.Env = append(os.Environ(), "NPM_CONFIG_LOGLEVEL=error", "NPM_CONFIG_OFFLINE=true", "NPM_CONFIG_UPDATE_NOTIFIER=false")
		command.Dir = os.TempDir()
	} else {
		command = exec.Command(runtime.command, "--version")
	}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("required managed client %s is unavailable: %v", runtime.name, err)
	}
	return strings.TrimSpace(string(output))
}

func workflowOwnerEnvironment(t *testing.T, workDir string) []string {
	t.Helper()
	path := os.Getenv("PATH")
	if path == "" {
		t.Fatal("PATH is required to start installed managed clients")
	}
	npmCache, err := exec.Command("npm", "config", "get", "cache").Output()
	if err != nil {
		t.Fatalf("read local npm cache path: %v", err)
	}
	env := []string{
		"PATH=" + path,
		"HOME=" + workDir,
		"TMPDIR=" + workDir,
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"NO_BROWSER=1",
		"KANDEV_DEBUG_AGENT_MESSAGES=false",
		"KANDEV_DEBUG_LOG_DIR=" + filepath.Join(workDir, "agent-log"),
		"CODEX_HOME=" + filepath.Join(workDir, "codex-home"),
		"NPM_CONFIG_CACHE=" + strings.TrimSpace(string(npmCache)),
	}
	return env
}

func mergeWorkflowOwnerEnvironment(base []string, extra map[string]string) []string {
	for key, value := range extra {
		base = append(base, key+"="+value)
	}
	return base
}

func writeWorkflowOwnerOpenCodeConfig(workDir, modelURL string) error {
	config := map[string]any{
		"model": "openai/workflow-owner-test",
		"provider": map[string]any{
			"openai": map[string]any{
				"name":    "Kandev local test",
				"npm":     "@ai-sdk/openai-compatible",
				"options": map[string]any{"baseURL": modelURL + "/v1", "apiKey": "workflow-owner-test"},
				"models": map[string]any{"workflow-owner-test": map[string]any{
					"name": "Workflow owner test", "tool_call": true,
				}},
			},
		},
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workDir, "opencode.json"), encoded, 0o600)
}

func workflowOwnerMCPURL(t *testing.T, hostURL string, server *mcpserver.Server, turnID string) string {
	t.Helper()
	token, err := server.RegisterWorkflowInvocation(turnID)
	if err != nil {
		t.Fatalf("register workflow turn: %v", err)
	}
	return hostURL + "/mcp?workflow_invocation_token=" + url.QueryEscape(token)
}

func workflowOwnerStaleMCPClient(t *testing.T, endpoint string) *mcpclient.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	client, err := mcpclient.NewStreamableHttpClient(endpoint)
	if err != nil {
		t.Fatalf("create old MCP client: %v", err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatalf("start old MCP client: %v", err)
	}
	_, err = client.Initialize(ctx, mcplib.InitializeRequest{Params: mcplib.InitializeParams{
		ProtocolVersion: mcplib.LATEST_PROTOCOL_VERSION,
		ClientInfo:      mcplib.Implementation{Name: "workflow-owner-stale-client", Version: "1"},
	}})
	if err != nil {
		_ = client.Close()
		t.Fatalf("initialize old MCP client: %v", err)
	}
	tools, err := client.ListTools(ctx, mcplib.ListToolsRequest{})
	if err != nil {
		_ = client.Close()
		t.Fatalf("list tools from current workflow endpoint: %v", err)
	}
	foundCompletion := false
	for _, tool := range tools.Tools {
		if tool.Name == "step_complete_kandev" {
			foundCompletion = true
			break
		}
	}
	if !foundCompletion {
		_ = client.Close()
		t.Fatal("workflow endpoint did not expose step_complete_kandev")
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

type workflowOwnerModel struct {
	mu       sync.Mutex
	requests int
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
	var payload map[string]any
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid model request", http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.requests++
	m.mu.Unlock()
	writeWorkflowOwnerModelResponse(w, request, "", false, modelRequestStreaming(payload))
}

func modelRequestStreaming(payload map[string]any) bool {
	stream, _ := payload["stream"].(bool)
	return stream
}

func writeWorkflowOwnerModelResponse(w http.ResponseWriter, request *http.Request, toolName string, callTool, streaming bool) {
	if strings.HasSuffix(request.URL.Path, "/responses") {
		writeWorkflowOwnerResponsesResponse(w, toolName, callTool, streaming)
		return
	}
	writeWorkflowOwnerChatResponse(w, toolName, callTool, streaming)
}

func writeWorkflowOwnerJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeWorkflowOwnerChatResponse(w http.ResponseWriter, toolName string, callTool, streaming bool) {
	arguments := `{"summary":"managed runtime owner completion"}`
	responseID := "chatcmpl-workflow-owner"
	message := map[string]any{"role": "assistant", "content": "The owner signal is complete."}
	finishReason := "stop"
	if callTool {
		message["content"] = nil
		message["tool_calls"] = []any{map[string]any{
			"id": "workflow-owner-call", "type": "function",
			"function": map[string]any{"name": toolName, "arguments": arguments},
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
		writeWorkflowOwnerSSE(w, flusher, map[string]any{"id": responseID, "object": "chat.completion.chunk", "created": 1, "model": "workflow-owner-test", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "workflow-owner-call", "type": "function", "function": map[string]any{"name": toolName, "arguments": arguments}}}}, "finish_reason": nil}}})
	} else {
		writeWorkflowOwnerSSE(w, flusher, map[string]any{"id": responseID, "object": "chat.completion.chunk", "created": 1, "model": "workflow-owner-test", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": "The owner signal is complete."}, "finish_reason": nil}}})
	}
	writeWorkflowOwnerSSE(w, flusher, map[string]any{"id": responseID, "object": "chat.completion.chunk", "created": 1, "model": "workflow-owner-test", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finishReason}}})
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func writeWorkflowOwnerResponsesResponse(w http.ResponseWriter, toolName string, callTool, streaming bool) {
	arguments := `{"summary":"managed runtime owner completion"}`
	output := map[string]any{
		"id": "workflow-owner-message", "type": "message", "role": "assistant",
		"content": []any{map[string]any{"type": "output_text", "text": "The owner signal is complete."}},
	}
	if callTool {
		output = map[string]any{
			"id": "workflow-owner-function", "type": "function_call", "call_id": "workflow-owner-call",
			"name": toolName, "arguments": arguments,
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
	if callTool {
		writeWorkflowOwnerResponseEvent(w, flusher, "response.function_call_arguments.delta", map[string]any{
			"type": "response.function_call_arguments.delta", "item_id": output["id"], "output_index": 0, "delta": arguments,
		})
		writeWorkflowOwnerResponseEvent(w, flusher, "response.function_call_arguments.done", map[string]any{
			"type": "response.function_call_arguments.done", "item_id": output["id"], "output_index": 0, "arguments": arguments,
		})
	} else {
		writeWorkflowOwnerResponseEvent(w, flusher, "response.output_text.delta", map[string]any{
			"type": "response.output_text.delta", "item_id": output["id"], "output_index": 0, "content_index": 0, "delta": "The owner signal is complete.",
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
