package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/types"
	p "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

const (
	ompConfigurationCommand = "mcp-kandev_configuration get_mcp_config_kandev --help"
	ompDiagnosticsCommand   = "mcp__kandev_diagnostics_get_diagnostic_bundle_kandev --help"
)

// TestProviderReplacementOMP uses a pinned native OMP binary, an isolated
// profile and a local model endpoint. It never uses live credentials or a
// user's conversation.
func TestProviderReplacementOMP(t *testing.T) {
	binary := os.Getenv("KANDEV_OMP_MCP_CONFORMANCE_BIN")
	if binary == "" {
		t.Skip("set KANDEV_OMP_MCP_CONFORMANCE_BIN to a verified OMP 19.8.14 binary")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the pinned OMP conformance binary and service fixture require Linux amd64")
	}
	if !ompPythonAvailable(t) {
		t.Skip("OMP Python eval requires Python 3.8 or later")
	}

	home := t.TempDir()
	configDir := filepath.Join(home, ".omp", "agent")
	require.NoError(t, os.MkdirAll(configDir, 0700))
	model := newOMPConformanceModel()
	modelServer := httptest.NewServer(http.HandlerFunc(model.serveHTTP))
	defer modelServer.Close()
	models := fmt.Sprintf("providers:\n  conformance:\n    baseUrl: %q\n    api: openai-completions\n    apiKey: fixture\n    models:\n      - id: conformance\n        name: Conformance\n        contextWindow: 8192\n        maxTokens: 1024\n", modelServer.URL+"/v1")
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "models.yml"), []byte(models), 0600))
	settings := "modelRoles:\n  default: conformance/conformance\ntools:\n  approvalMode: yolo\nlaunch:\n  enabled: true\n"
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "config.yml"), []byte(settings), 0600))

	actions := []ompConformanceAction{
		{marker: "OMP_CONFORMANCE_PY", tool: "eval", arguments: map[string]any{"language": "py", "code": "from pathlib import Path\nPath('omp-conformance-python').write_text('ok')", "title": "python conformance"}},
		{marker: "OMP_CONFORMANCE_JS", tool: "eval", arguments: map[string]any{"language": "js", "code": "await Bun.write('omp-conformance-javascript', 'ok')", "title": "javascript conformance"}},
		{marker: "OMP_CONFORMANCE_BASH", tool: "bash", arguments: map[string]any{"command": ompPackageProbeCommand("omp-conformance-bash")}},
		{marker: "OMP_CONFORMANCE_DETACHED", tool: "eval", arguments: map[string]any{"language": "py", "code": "import os\nos.system('sleep 90 & echo $! > omp-conformance-detached')", "title": "background command"}},
		{marker: "OMP_CONFORMANCE_PACKAGES_CONFIG", tool: "bash", arguments: map[string]any{"command": ompPackageProbeCommand("omp-conformance-package-configuration")}},
		{marker: "OMP_CONFORMANCE_SERVICE", tool: "bash", arguments: map[string]any{"command": "sleep 90", "name": "kandev-mcp-conformance-service"}},
	}
	model.setActions(actions)

	var nativeID string
	s, _ := newNativeProviderFixture(t, func(cfg *config.InstanceConfig) {
		cfg.AgentType = "omp-acp"
		cfg.Protocol = "acp"
		cfg.PreferACPV2 = true
		cfg.AgentArgs = []string{binary, "acp"}
		cfg.AgentEnv = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	}, func(ctx context.Context, provider adapter.AgentAdapter, servers []types.McpServer) {
		var err error
		nativeID, err = provider.NewSession(ctx, servers)
		require.NoError(t, err)
		require.NotEmpty(t, nativeID)
		require.NoError(t, provider.Prompt(ctx, "OMP_CONFORMANCE_PY: run the Python eval action and then answer.", nil, 1))
	})
	t.Cleanup(func() {
		if !model.wasCalled("OMP_CONFORMANCE_SERVICE") {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, "ps", "kill", "kandev-mcp-conformance-service", "--dir", s.cfg.WorkDir)
		cmd.Dir = s.cfg.WorkDir
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, "clean up named OMP service: %s", output)
	})
	require.Equal(t, uint16(1), s.procMgr.ACPProtocolVersion(), "OMP 19.8.14 should select ACP v1 when ACP v2 is preferred")
	after := awaitConformanceTurn(t, s, 0)
	assertOMPArtifact(t, s.cfg.WorkDir, "omp-conformance-python")
	applyOMPConformancePackages(t, s, nativeID, "after-python", "OMP_CONFORMANCE_PY", p.PackageConfiguration, p.PackageDiagnostics, model)

	for index, action := range actions[1:3] {
		generation := uint64(index + 2)
		prompt := action.marker + ": invoke the scripted tool call and then answer."
		require.NoError(t, s.procMgr.GetAdapter().Prompt(t.Context(), prompt, nil, generation))
		after = awaitConformanceTurn(t, s, after)
		if action.marker == "OMP_CONFORMANCE_BASH" {
			requireOMPCommandExit(t, s.cfg.WorkDir, "configuration", 127)
			requireOMPCommandExit(t, s.cfg.WorkDir, "diagnostics", 0)
		}
		assertOMPArtifact(t, s.cfg.WorkDir, map[string]string{
			"OMP_CONFORMANCE_JS":   "omp-conformance-javascript",
			"OMP_CONFORMANCE_BASH": "omp-conformance-bash",
		}[action.marker])
		if action.marker == "OMP_CONFORMANCE_JS" {
			requireOMPConversationHistory(t, model, action.marker, "OMP_CONFORMANCE_PY")
		} else {
			requireOMPConversationHistory(t, model, action.marker, "OMP_CONFORMANCE_PY", "OMP_CONFORMANCE_JS")
		}
		applyOMPConformancePackages(t, s, nativeID, "after-"+strings.ToLower(strings.TrimPrefix(action.marker, "OMP_CONFORMANCE_")), action.marker, p.PackageDiagnostics, p.PackageConfiguration, model)
	}

	detached := actions[3]
	require.NoError(t, s.procMgr.GetAdapter().Prompt(t.Context(), detached.marker+": start the background command and answer.", nil, 4))
	after = awaitConformanceTurn(t, s, after)
	pidText, err := os.ReadFile(filepath.Join(s.cfg.WorkDir, "omp-conformance-detached"))
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidText)))
	require.NoError(t, err)
	command, err := os.FindProcess(pid)
	require.NoError(t, err)
	t.Cleanup(func() { _ = command.Kill() })
	requireOMPReplacementBlocked(t, s, nativeID, "omp-detached-command")
	require.NoError(t, command.Kill(), "the background command must outlive the check")
	applyOMPConformancePackages(t, s, nativeID, "after-detached", detached.marker, p.PackageConfiguration, p.PackageDiagnostics, model)

	packageConfig := actions[4]
	require.NoError(t, s.procMgr.GetAdapter().Prompt(t.Context(), packageConfig.marker+": check which Kandev package commands are available, then answer.", nil, 5))
	after = awaitConformanceTurn(t, s, after)
	requireOMPCommandExit(t, s.cfg.WorkDir, "configuration", 0)
	requireOMPCommandExit(t, s.cfg.WorkDir, "diagnostics", 127)
	assertOMPArtifact(t, s.cfg.WorkDir, "omp-conformance-package-configuration")
	requireOMPConversationHistory(t, model, packageConfig.marker, "OMP_CONFORMANCE_PY", "OMP_CONFORMANCE_JS", "OMP_CONFORMANCE_BASH", "OMP_CONFORMANCE_DETACHED")

	service := actions[5]
	require.NoError(t, s.procMgr.GetAdapter().Prompt(t.Context(), service.marker+": start the named service and answer.", nil, 6))
	_ = awaitConformanceTurn(t, s, after)
	requireOMPReplacementBlocked(t, s, nativeID, "omp-named-service")
}

// requireOMPReplacementBlocked first waits out the interval in which a finished
// turn has not settled yet, so that only live work can reject the replacement.
func requireOMPReplacementBlocked(t *testing.T, s *Server, nativeID, operation string) {
	t.Helper()
	time.Sleep(2 * time.Second)
	source, err := s.procMgr.ProviderReplacementSource()
	require.NoError(t, err)
	require.Equal(t, nativeID, source.NativeSessionID)
	require.ErrorContains(t, s.verifyProviderReplacementSource(t.Context(), source), "provider background work has not settled")
	generation := s.procMgr.ProcessGeneration()
	replacementControlRequest(t, s, types.ProviderReplacementRequest{Action: "prepare", OperationID: operation, Source: source}, http.StatusConflict)
	require.Equal(t, generation, s.procMgr.ProcessGeneration())
	require.Equal(t, nativeID, s.procMgr.GetSessionID())
}

func ompPackageProbeCommand(artifact string) string {
	return fmt.Sprintf(`printf 'ok' > %s
if %s > omp-conformance-configuration-output 2>&1; then
	echo 0 > omp-conformance-configuration-exit
else
	status=$?
	echo "$status" > omp-conformance-configuration-exit
fi
if %s > omp-conformance-diagnostics-output 2>&1; then
	echo 0 > omp-conformance-diagnostics-exit
else
	status=$?
	echo "$status" > omp-conformance-diagnostics-exit
fi`, artifact, ompConfigurationCommand, ompDiagnosticsCommand)
}

func requireOMPCommandExit(t *testing.T, workDir, command string, want int) {
	t.Helper()
	outputPath := filepath.Join(workDir, "omp-conformance-"+command+"-output")
	output, err := os.ReadFile(outputPath)
	require.NoError(t, err)
	exitPath := filepath.Join(workDir, "omp-conformance-"+command+"-exit")
	exitText, err := os.ReadFile(exitPath)
	require.NoError(t, err)
	exit, err := strconv.Atoi(strings.TrimSpace(string(exitText)))
	require.NoError(t, err)
	require.Equal(t, want, exit, "%s command output: %s", command, output)
}

func ompPythonAvailable(t *testing.T) bool {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		return false
	}
	output, err := exec.Command(python, "--version").CombinedOutput()
	if err != nil {
		return false
	}
	fields := strings.Fields(string(output))
	if len(fields) != 2 {
		return false
	}
	parts := strings.Split(fields[1], ".")
	if len(parts) < 2 {
		return false
	}
	major, majorErr := strconv.Atoi(parts[0])
	minor, minorErr := strconv.Atoi(parts[1])
	return majorErr == nil && minorErr == nil && (major > 3 || major == 3 && minor >= 8)
}

func assertOMPArtifact(t *testing.T, workDir, name string) {
	t.Helper()
	path := filepath.Join(workDir, name)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(path)
		return err == nil && string(content) == "ok"
	}, 5*time.Second, 50*time.Millisecond, "OMP tool should write %s", name)
}

func requireOMPConversationHistory(t *testing.T, model *ompConformanceModel, current string, previous ...string) {
	t.Helper()
	found := false
	for _, request := range model.requestsSince(0) {
		if !strings.Contains(request, current) {
			continue
		}
		includesHistory := true
		for _, marker := range previous {
			if strings.Count(request, marker) != 1 {
				includesHistory = false
				break
			}
		}
		if includesHistory {
			found = true
			break
		}
	}
	require.True(t, found, "the resumed OMP conversation should retain each prior user prompt once")
}

func applyOMPConformancePackages(t *testing.T, s *Server, nativeID, operation, promptMarker string, include, exclude p.PackageID, model *ompConformanceModel) {
	t.Helper()
	source, err := s.procMgr.ProviderReplacementSource()
	require.NoError(t, err)
	require.Equal(t, nativeID, source.NativeSessionID)
	settled := false
	var settlementErr error
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		settlementErr = s.verifyProviderReplacementSource(t.Context(), source)
		if settlementErr == nil {
			settled = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !settled {
		processes, processErr := exec.Command("ps", "-eo", "pid,ppid,pgid,lstart,comm,args").CombinedOutput()
		var relevant []string
		for _, line := range strings.Split(string(processes), "\n") {
			if strings.Contains(line, "omp-linux-x64") || strings.Contains(line, "omp daemon") || strings.Contains(line, "omp-python-runner") || strings.Contains(line, "__omp_worker") {
				relevant = append(relevant, line)
			}
		}
		t.Fatalf("OMP should settle after its helper remains idle: %v; process snapshot error: %v\n%s", settlementErr, processErr, strings.Join(relevant, "\n"))
	}
	modelCalls := model.calls.Load()
	replaceConformancePackages(t, s, source, operation, include, exclude)
	require.Equal(t, nativeID, s.procMgr.GetSessionID())
	for _, request := range model.requestsSince(int(modelCalls)) {
		require.NotContains(t, request, promptMarker, "MCP replacement must not replay the current session prompt")
	}
}

type ompConformanceAction struct {
	marker    string
	tool      string
	arguments map[string]any
}

type ompConformanceModel struct {
	mu       sync.Mutex
	actions  map[string]ompConformanceAction
	called   map[string]bool
	requests []string
	calls    atomic.Int32
	toolIDs  atomic.Int32
}

func newOMPConformanceModel() *ompConformanceModel {
	return &ompConformanceModel{actions: make(map[string]ompConformanceAction), called: make(map[string]bool)}
}

func (m *ompConformanceModel) setActions(actions []ompConformanceAction) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, action := range actions {
		m.actions[action.marker] = action
	}
}

func (m *ompConformanceModel) requestsSince(offset int) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if offset >= len(m.requests) {
		return nil
	}
	return append([]string(nil), m.requests[offset:]...)
}

func (m *ompConformanceModel) wasCalled(marker string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.called[marker]
}

func (m *ompConformanceModel) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":[{"id":"conformance","object":"model"}],"object":"list"}`)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		http.NotFound(w, r)
		return
	}
	var request struct {
		Stream   bool `json:"stream"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Name     string `json:"name"`
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid completion request", http.StatusBadRequest)
		return
	}
	m.calls.Add(1)
	latestUser := ""
	for _, message := range request.Messages {
		if message.Role == "user" {
			latestUser = ompContentText(message.Content)
		}
	}
	serializedMessages, _ := json.Marshal(request.Messages)

	m.mu.Lock()
	m.requests = append(m.requests, string(serializedMessages))
	var action ompConformanceAction
	for marker, candidate := range m.actions {
		if strings.Contains(latestUser, marker) {
			action = candidate
			break
		}
	}
	invoke := action.marker != "" && !m.called[action.marker]
	if invoke {
		m.called[action.marker] = true
	}
	m.mu.Unlock()
	if !invoke {
		writeOMPCompletion(w, request.Stream, nil, "OMP_CONFORMANCE", "stop")
		return
	}
	toolName := action.tool
	for _, tool := range request.Tools {
		name := tool.Name
		if name == "" {
			name = tool.Function.Name

		}
		if name == toolName {
			callID := fmt.Sprintf("omp-conformance-call-%d", m.toolIDs.Add(1))
			writeOMPCompletion(w, request.Stream, &ompCompletionToolCall{ID: callID, Name: toolName, Arguments: action.arguments}, "", "tool_calls")
			return
		}
	}
	http.Error(w, fmt.Sprintf("OMP did not advertise tool %q for %s", toolName, action.marker), http.StatusInternalServerError)
}

func ompContentText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return string(raw)
}

type ompCompletionToolCall struct {
	ID        string
	Name      string
	Arguments map[string]any
}

func writeOMPCompletion(w http.ResponseWriter, stream bool, call *ompCompletionToolCall, content, finishReason string) {
	id := "omp-conformance-response"
	message := map[string]any{"role": "assistant", "content": content}
	if call != nil {
		arguments, _ := json.Marshal(call.Arguments)
		message["content"] = nil
		message["tool_calls"] = []any{map[string]any{
			"id": call.ID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": string(arguments)},
		}}
	}
	if !stream {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": "conformance", "choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": finishReason}}})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	var delta map[string]any
	if call != nil {
		arguments, _ := json.Marshal(call.Arguments)
		delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{
			"index": 0, "id": call.ID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": string(arguments)},
		}}}
	} else {
		delta = map[string]any{"role": "assistant", "content": content}
	}
	writeOMPStreamChunk(w, id, delta, nil)
	writeOMPStreamChunk(w, id, map[string]any{}, finishReason)
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func writeOMPStreamChunk(w http.ResponseWriter, id string, delta map[string]any, finishReason any) {
	chunk := map[string]any{"id": id, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": "conformance", "choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finishReason}}}
	data, _ := json.Marshal(chunk)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}
