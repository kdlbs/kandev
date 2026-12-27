package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/pkg/agent"
	ws "github.com/kandev/kandev/pkg/websocket"
	mcpclient "github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"go.uber.org/zap"
)

const codexACPTestVersion = "2.14.1"

func TestWorkflowOwnerClients(t *testing.T) {
	if os.Getenv("KANDEV_WORKFLOW_OWNER_CLIENTS") != "1" {
		t.Skip("locally installed Codex ACP and OpenCode ACP runtimes required; set KANDEV_WORKFLOW_OWNER_CLIENTS=1")
	}
	gin.SetMode(gin.ReleaseMode)
	for _, runtime := range []workflowOwnerRuntime{
		{name: "codex-acp", command: "npx"},
		{name: "opencode-acp", command: "opencode"},
	} {
		for _, role := range []workflowOwnerClientRole{
			{name: "owner", sessionID: "session-owner", owner: true},
			{name: "referenced_owner", sessionID: "session-referenced", owner: true},
			{name: "peer", sessionID: "session-peer", owner: false, ownerSessionID: "session-owner"},
		} {
			t.Run(runtime.name+"/"+role.name, func(t *testing.T) {
				t.Logf("managed client versions: %s", workflowOwnerRuntimeVersion(t, runtime))
				runWorkflowOwnerClient(t, runtime, role)
			})
		}
	}
}

type workflowOwnerClientRole struct {
	name           string
	sessionID      string
	owner          bool
	ownerSessionID string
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

func runWorkflowOwnerClient(t *testing.T, runtime workflowOwnerRuntime, role workflowOwnerClientRole) {
	t.Helper()
	model := newWorkflowOwnerModel()
	modelServer := httptest.NewServer(model)
	t.Cleanup(modelServer.Close)

	sessionID := role.sessionID
	ownerSessionID := role.sessionID
	if !role.owner {
		ownerSessionID = role.ownerSessionID
	}
	currentTurnID := "turn-owner"
	if role.owner {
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

	firstEndpoint := workflowOwnerBoundMCPURL(t, mcpHTTP.URL, mcp, "turn-initial")
	workDir := t.TempDir()
	adapterProcess := startWorkflowOwnerAdapter(t, runtime, modelServer.URL, workDir)
	adapterClient := adapterProcess.client
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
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
	model.QueueToolCall("initial owner turn")
	if err := adapterClient.Prompt(ctx, "Call step_complete_kandev for the first owner turn.", nil, 1); err != nil {
		t.Fatalf("prompt managed %s client: %v", runtime.name, err)
	}
	if model.RequestCount() < 2 {
		t.Fatalf("managed %s client did not emit and finish its workflow tool call (requests=%d)", runtime.name, model.RequestCount())
	}
	if countWorkflowOwnerMCPMethod(probe.Methods(), "tools/list") == 0 {
		t.Fatalf("managed %s client did not discover tools through MCP: %v", runtime.name, probe.Methods())
	}
	if countWorkflowOwnerMCPMethod(probe.Methods(), "tools/call") == 0 {
		t.Fatalf("managed %s client did not issue step_complete_kandev through MCP: %v", runtime.name, probe.Methods())
	}

	if !role.owner {
		calls := backend.Calls()
		if len(calls) != 1 || calls[0].Accepted || calls[0].SessionID != sessionID || calls[0].TurnID != "turn-initial" {
			t.Fatalf("peer managed completion calls=%+v, want one rejected call bound to its session and turn", calls)
		}
		t.Logf("managed client peer call: MCP attachment acknowledged, rejected handler readback=%+v, methods=%v", calls[0], probe.Methods())
		return
	}

	secondEndpoint := workflowOwnerBoundMCPURL(t, mcpHTTP.URL, mcp, "turn-resumed")
	backend.SetCurrentTurn("turn-resumed")
	if runtime.name == "codex-acp" {
		// Codex ACP caches the first MCP connection for the process lifetime.
		// Production reattachment stops the idle transport process and resumes
		// the same native conversation on a fresh process with the same
		// CODEX_HOME and workdir.
		if err := adapterProcess.Stop(); err != nil {
			t.Fatalf("stop idle Codex transport: %v", err)
		}
		adapterProcess = startWorkflowOwnerAdapter(t, runtime, modelServer.URL, workDir)
		adapterClient = adapterProcess.client
	}
	if err := resumeWorkflowOwnerSession(ctx, adapterClient, nativeSessionID, []agenttypes.McpServer{{
		Name: "kandev", Type: "http", URL: secondEndpoint,
	}}); err != nil {
		t.Fatalf("resume managed %s conversation: %v", runtime.name, err)
	}
	if adapterClient.GetSessionID() != nativeSessionID {
		t.Fatalf("resume replaced native conversation %q with %q", nativeSessionID, adapterClient.GetSessionID())
	}

	requestsBeforeResume := model.RequestCount()
	model.QueueToolCall("resumed owner turn")
	if err := adapterClient.Prompt(ctx, "Call step_complete_kandev for the resumed owner turn.", nil, 2); err != nil {
		t.Fatalf("prompt resumed managed %s client: %v", runtime.name, err)
	}
	if model.RequestCount() <= requestsBeforeResume {
		t.Fatalf("resumed managed %s client did not continue its native conversation", runtime.name)
	}

	// The stale route remains addressable but cannot authorize the resumed
	// owner turn.
	staleClient := workflowOwnerStaleMCPClient(t, firstEndpoint)
	staleResult, staleLatency, err := callWorkflowOwnerCompletion(ctx, staleClient, "late stale connection")
	if err != nil {
		t.Fatalf("call completion through stale MCP connection: %v", err)
	}
	if staleResult == nil || !staleResult.IsError {
		t.Fatalf("stale MCP connection result = %+v, want owner rejection", staleResult)
	}

	issued := model.IssuedCalls()
	if len(issued) != 2 {
		t.Fatalf("model issued tool calls = %+v, want initial and resumed workflow calls", issued)
	}
	if issued[0].Summary != "initial owner turn" || issued[1].Summary != "resumed owner turn" ||
		issued[0].CallID == "" || issued[1].CallID == "" || issued[0].CallID == issued[1].CallID {
		t.Fatalf("model issued tool calls = %+v, want distinct call IDs and summaries", issued)
	}

	calls := backend.Calls()
	if len(calls) != 3 {
		t.Fatalf("owner completion calls = %+v, MCP methods=%v; want initial managed, resumed managed, and stale direct calls", calls, probe.Methods())
	}
	if !calls[0].Accepted || calls[0].TurnID != "turn-initial" || calls[0].SessionID != sessionID || calls[0].Summary != "initial owner turn" {
		t.Fatalf("initial owner call = %+v, want accepted initial turn", calls[0])
	}
	if !calls[1].Accepted || calls[1].TurnID != "turn-resumed" || calls[1].SessionID != sessionID || calls[1].Summary != "resumed owner turn" {
		t.Fatalf("resumed owner call = %+v, want accepted second model tool call on resumed route", calls[1])
	}
	if calls[2].Accepted || calls[2].TurnID != "turn-initial" || calls[2].Summary != "late stale connection" {
		t.Fatalf("stale owner call = %+v, want rejected original turn", calls[2])
	}
	t.Logf("managed client %s journey: fresh transport=%t native conversation retained, model calls=%+v, MCP methods=%v, model requests=%d, stale latency=%s",
		role.name, runtime.name == "codex-acp", issued, probe.Methods(), model.RequestCount(), staleLatency)
}

type workflowOwnerSessionResumer interface {
	ResumeSession(ctx context.Context, sessionID string, mcpServers []agenttypes.McpServer) error
}

func resumeWorkflowOwnerSession(
	ctx context.Context,
	client adapter.AgentAdapter,
	sessionID string,
	mcpServers []agenttypes.McpServer,
) error {
	if capabilities, ok := client.(adapter.SessionCapabilityProvider); ok &&
		capabilities.SupportsSessionResume() {
		if resumer, ok := client.(workflowOwnerSessionResumer); ok {
			return resumer.ResumeSession(ctx, sessionID, mcpServers)
		}
	}
	return client.LoadSession(ctx, sessionID, mcpServers)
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

type workflowOwnerAdapterProcess struct {
	client adapter.AgentAdapter
	stop   func() error
}

func (p *workflowOwnerAdapterProcess) Stop() error {
	if p == nil || p.stop == nil {
		return nil
	}
	return p.stop()
}

func startWorkflowOwnerAdapter(t *testing.T, runtime workflowOwnerRuntime, modelURL, workDir string) *workflowOwnerAdapterProcess {
	t.Helper()
	if workDir == "" {
		workDir = t.TempDir()
	}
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
	var stopOnce sync.Once
	var stopErr error
	stop := func() error {
		stopOnce.Do(func() {
			_ = protocolAdapter.Close()
			processTree.Kill(cmd)
			cancel()
			select {
			case <-waited:
			case <-time.After(5 * time.Second):
				stopErr = fmt.Errorf("%s runtime did not stop", runtime.name)
			}
		})
		return stopErr
	}
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("%s runtime did not stop after the test", runtime.name)
		}
	})
	if err := protocolAdapter.Connect(stdin, stdout); err != nil {
		_ = stop()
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
		_ = stop()
		t.Fatalf("initialize locally installed %s runtime: %v", runtime.name, err)
	}
	return &workflowOwnerAdapterProcess{client: protocolAdapter, stop: stop}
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

type workflowOwnerInvocationSetter struct {
	server *mcpserver.Server
	mu     sync.Mutex
	tokens map[string]string
}

func (s *workflowOwnerInvocationSetter) SetWorkflowInvocationID(_ context.Context, _ string, turnID string) error {
	token, err := s.server.RegisterWorkflowInvocation(turnID)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.tokens == nil {
		s.tokens = map[string]string{}
	}
	s.tokens[turnID] = token
	s.mu.Unlock()
	return nil
}

func workflowOwnerBoundMCPURL(t *testing.T, hostURL string, server *mcpserver.Server, turnID string) string {
	t.Helper()
	turn := &models.Turn{ID: turnID, Metadata: map[string]interface{}{
		models.TurnMetaKeyWorkflowStepIDAtStart:            "step-owner",
		models.TurnMetaKeyWorkflowSessionOwnerEpochAtStart: 1,
	}}
	setter := &workflowOwnerInvocationSetter{server: server}
	if err := executor.BindWorkflowInvocationForTurn(context.Background(), setter, "execution-owner", turn); err != nil {
		t.Fatalf("production workflow invocation binding rejected protected turn: %v", err)
	}
	setter.mu.Lock()
	token := setter.tokens[turnID]
	setter.mu.Unlock()
	if token == "" {
		t.Fatal("production workflow invocation binding did not register a route token")
	}
	return hostURL + "/mcp?workflow_invocation_token=" + url.QueryEscape(token)
}

func TestWorkflowOwnerLegacyBindingOptOut(t *testing.T) {
	setter := &workflowOwnerInvocationSetter{}
	legacy := &models.Turn{ID: "turn-legacy", Metadata: map[string]interface{}{
		models.TurnMetaKeyWorkflowStepIDAtStart: "step-legacy",
	}}
	if err := executor.BindWorkflowInvocationForTurn(context.Background(), setter, "execution-legacy", legacy); err != nil {
		t.Fatalf("legacy workflow turn must opt out of mandatory reattachment: %v", err)
	}
	setter.mu.Lock()
	registered := len(setter.tokens)
	setter.mu.Unlock()
	if registered != 0 {
		t.Fatal("legacy workflow turn must not require a dedicated invocation endpoint")
	}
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
	t.Cleanup(func() { _ = client.Close() })
	return client
}
