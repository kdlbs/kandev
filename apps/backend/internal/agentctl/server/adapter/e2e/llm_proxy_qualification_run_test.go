//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	llmproxyserver "github.com/kandev/kandev/internal/agentctl/llmproxy"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/config"
	"github.com/kandev/kandev/internal/agentctl/server/process"
	agenttypes "github.com/kandev/kandev/internal/agentctl/types"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types/llmproxy"
	"github.com/kandev/kandev/internal/common/logger"
	commonopencode "github.com/kandev/kandev/internal/common/opencode"
)

func runLLMProxyQualification(t *testing.T, spec proxyQualificationCase, routeID string) {
	t.Helper()
	spec = qualificationStagedSpec(spec)
	startedAt := time.Now().UTC()
	evidence := proxyQualificationEvidence{
		RunID: os.Getenv("KANDEV_QUALIFY_RUN_ID"),
		Case:  spec.CaseID, Route: routeID, Agent: spec.AgentID, Adapter: string(spec.Adapter),
		RuntimePackage: spec.RuntimePackage, RuntimeFamily: spec.RuntimeFamily,
		OS: runtimeGOOS(), Architecture: runtimeGOARCH(), Generations: 2,
		Routes: []string{routeID}, Checks: map[string]bool{},
		StartedAt: startedAt,
	}
	evidencePath := qualificationEvidencePath(os.Getenv(qualifyEvidenceEnv), spec.CaseID, routeID)
	defer func() {
		evidence.CompletedAt = time.Now().UTC()
		if t.Failed() {
			evidence.Outcome = "failed"
			evidence.Failure = sanitizeQualificationFailure(strings.Join([]string{t.Name()}, ""))
		} else if evidence.Outcome == "" {
			evidence.Outcome = "passed"
		}
		writeQualificationEvidence(evidencePath, evidence)
	}()

	command := strings.TrimSpace(os.Getenv(spec.CommandEnv))
	if command == "" {
		evidence.Outcome = "unavailable"
		evidence.Failure = "runtime command is not staged"
		t.Fatalf("qualification runtime for %s is unavailable: %s is empty", spec.CaseID, spec.CommandEnv)
	}
	evidence.Command = command
	evidence.RuntimeVersion = strings.TrimSpace(os.Getenv(qualifyCaseVersionEnv))
	if evidence.RuntimeVersion == "" {
		evidence.RuntimeVersion = "unknown"
	}
	contract, ok := qualificationRouteSpec(routeID)
	if !ok {
		evidence.Outcome = "failed"
		t.Fatalf("unsupported qualification route %q", routeID)
	}

	baseRoot := os.Getenv(qualifyRootEnv)
	if baseRoot == "" {
		baseRoot = t.TempDir()
	} else if err := os.MkdirAll(baseRoot, 0o700); err != nil {
		t.Fatalf("create qualification root: %v", err)
	}
	stateRoot := filepath.Join(baseRoot, "state")
	workspace := setupWorkspace(t)
	homeOne := filepath.Join(baseRoot, "home-1")
	homeTwo := filepath.Join(baseRoot, "home-2")
	logsRoot := filepath.Join(baseRoot, "logs")
	tempRoot := filepath.Join(baseRoot, "tmp")
	for _, dir := range []string{stateRoot, homeOne, homeTwo, logsRoot, tempRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatalf("create qualification directory: %v", err)
		}
	}
	debugRoot := strings.TrimSpace(os.Getenv("KANDEV_DEBUG_LOG_DIR"))
	if os.Getenv("KANDEV_DEBUG_AGENT_MESSAGES") != "true" {
		t.Fatal("qualification requires KANDEV_DEBUG_AGENT_MESSAGES=true before the test process starts")
	}
	cleanLogs := filepath.Clean(logsRoot) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(debugRoot)+string(os.PathSeparator), cleanLogs) {
		t.Fatalf("KANDEV_DEBUG_LOG_DIR %q must stay inside the audited log root %q", debugRoot, logsRoot)
	}
	fixture := newQualificationFixture(t)
	testLogger := qualificationLogger(t)

	stateEnv := func(home string) map[string]string {
		env := map[string]string{
			"HOME": home, "TMPDIR": tempRoot, "TMP": tempRoot, "TEMP": tempRoot,
			"NO_BROWSER": "1", "CI": "1", "NO_COLOR": "1",
		}
		switch spec.AgentID {
		case "codex-acp", "codex-app-server":
			env["CODEX_HOME"] = filepath.Join(stateRoot, "codex")
		case "claude-acp":
			env["CLAUDE_CONFIG_DIR"] = filepath.Join(stateRoot, "claude")
		case "opencode-acp":
			env["XDG_DATA_HOME"] = filepath.Join(stateRoot, "xdg-data")
			env["XDG_CONFIG_HOME"] = filepath.Join(home, ".config")
			env["XDG_STATE_HOME"] = filepath.Join(home, ".local", "state")
		case "omp-acp":
			env["PI_CODING_AGENT_DIR"] = filepath.Join(stateRoot, "omp")
			env["XDG_DATA_HOME"] = filepath.Join(stateRoot, "xdg-data")
			env["XDG_CONFIG_HOME"] = filepath.Join(home, ".config")
			env["XDG_STATE_HOME"] = filepath.Join(home, ".local", "state")
		}
		return env
	}
	allow := qualificationBaseEnvironment()
	precreateQualificationStateDirs(t, stateEnv(homeOne))

	keyOne := qualificationUpstreamKey(t, 1)
	proxyOne, owner := installQualificationProxy(t, fixture, 1, routeID, keyOne, qualificationOwner(), 1)
	intentOne := qualificationIntent(t, spec, owner, routeID)
	var nonceOne string
	managerOne := startQualificationManager(t, spec, command, workspace, homeOne, stateEnv(homeOne), allow, intentOne, proxyOne, testLogger, func(nonce string) { nonceOne = nonce })
	adapterOne := initializeQualificationManager(t, managerOne)
	if nonceOne == "" {
		t.Fatal("manager did not report the first generation proxy nonce")
	}
	sessionID, err := adapterOne.NewSession(context.Background(), nil)
	if err != nil {
		t.Fatalf("create native session: %v", err)
	}
	if sessionID == "" {
		t.Fatal("native session ID is empty")
	}
	evidence.SessionID = sessionID
	selectQualificationModel(t, routeID, adapterOne)
	shared.FlushACPLogs()
	debugBefore := qualificationDebugLogSizes(t, debugRoot)
	eventsOne := collectQualificationTurn(t, managerOne, adapterOne, fixture, 1, qualificationTurnOnePrompt, qualificationTurnOneMarker, 1)
	if text := qualificationEventText(eventsOne); !strings.Contains(text, qualificationTurnOneMarker) {
		t.Fatalf("first turn response did not contain the streamed fixture marker: %q", text)
	}
	inputs := fixture.generationRequests(1)
	if len(inputs) == 0 {
		t.Fatal("fixture received no first-generation provider request")
	}
	for _, request := range inputs {
		qualificationAssertUpstream(t, contract, request, keyOne, nonceOne, "first")
		evidence.UpstreamPaths = append(evidence.UpstreamPaths, request.Path)
	}
	evidence.Checks["first_turn_streamed"] = true
	evidence.Checks["upstream_auth_confined"] = true
	shared.FlushACPLogs()
	evidence.Checks["debug_logs_present"] = qualificationDebugLogsPresent(t, debugRoot, debugBefore)
	assertQualificationScannerLeakControl(t, nonceOne)
	if spec.OpenCodeRuntime != nil {
		assertOpenCodeQualificationLayers(t, managerOne, spec, routeID)
		evidence.Checks["opencode_family_overlay"] = true
		if spec.OpenCodePluginOn {
			evidence.Checks["opencode_plugin_ready"] = true
		}
	}
	evidence.Checks["child_without_upstream_key"] = qualificationChildEnvironmentExcludes(t, managerOne, spec.NonceEnvVar, keyOne, nonceOne)
	evidence.Audits = append(evidence.Audits, scanQualificationRoots(t, "generation-1-live",
		[]qualificationScanRoot{
			{Kind: "home", Path: homeOne}, {Kind: "state", Path: stateRoot},
			{Kind: "workspace", Path: workspace}, {Kind: "logs", Path: logsRoot}, {Kind: "tmp", Path: tempRoot},
		}, []string{keyOne, nonceOne}).Summary())

	stopQualificationManager(t, managerOne)
	evidence.Audits = append(evidence.Audits, scanQualificationRoots(t, "generation-1-exit",
		[]qualificationScanRoot{
			{Kind: "home", Path: homeOne}, {Kind: "state", Path: stateRoot},
			{Kind: "workspace", Path: workspace}, {Kind: "logs", Path: logsRoot}, {Kind: "tmp", Path: tempRoot},
		}, []string{keyOne, nonceOne}).Summary())
	assertQualificationOverlayCleanup(t, homeOne)
	if err := os.RemoveAll(homeOne); err != nil {
		t.Fatalf("remove first-generation home before replacement: %v", err)
	}
	if _, err := os.Stat(homeOne); !os.IsNotExist(err) {
		t.Fatalf("first-generation home is still available to the replacement: %v", err)
	}

	evidence.Checks["stale_nonce_rejected"] = qualificationStaleNonceRejected(t, proxyOne, fixture, 1, nonceOne)
	evidence.Checks["overlay_cleanup"] = true

	precreateQualificationStateDirs(t, stateEnv(homeTwo))
	keyTwo := qualificationUpstreamKey(t, 2)
	ownerTwo := owner
	ownerTwo.HarnessGeneration = 2
	proxyTwo, _ := installQualificationProxy(t, fixture, 2, routeID, keyTwo, ownerTwo, 2)
	intentTwo := qualificationIntent(t, spec, ownerTwo, routeID)
	var nonceTwo string
	managerTwo := startQualificationManager(t, spec, command, workspace, homeTwo, stateEnv(homeTwo), allow, intentTwo, proxyTwo, testLogger, func(nonce string) { nonceTwo = nonce })
	adapterTwo := initializeQualificationManager(t, managerTwo)
	if nonceTwo == "" {
		t.Fatal("manager did not report the replacement proxy nonce")
	}
	if err := adapterTwo.LoadSession(context.Background(), sessionID, nil); err != nil {
		t.Fatalf("load native session %q on replacement: %v", sessionID, err)
	}
	if got := adapterTwo.GetSessionID(); got != sessionID {
		t.Fatalf("replacement native session ID = %q, want %q", got, sessionID)
	}
	selectQualificationModel(t, routeID, adapterTwo)
	eventsTwo := collectQualificationTurn(t, managerTwo, adapterTwo, fixture, 2, qualificationTurnTwoPrompt, qualificationTurnTwoMarker, 2)
	if text := qualificationEventText(eventsTwo); !strings.Contains(text, qualificationTurnTwoMarker) {
		t.Fatalf("replacement turn response did not contain the second streamed marker: %q", text)
	}
	evidence.Checks["native_session_identity"] = true
	evidence.Checks["replacement_streamed"] = true
	historySeen := false
	for _, request := range fixture.generationRequests(2) {
		qualificationAssertUpstream(t, contract, request, keyTwo, nonceTwo, "replacement")
		evidence.UpstreamPaths = append(evidence.UpstreamPaths, request.Path)
		if bytes.Contains(request.Body, []byte(qualificationTurnOnePrompt)) ||
			bytes.Contains(request.Body, []byte(qualificationTurnOneMarker)) {
			historySeen = true
		}
	}
	if !historySeen {
		t.Fatal("replacement provider turn did not carry first-turn native history")
	}
	evidence.Checks["native_history_loaded"] = true
	evidence.Checks["replacement_upstream_auth_confined"] = true
	if !qualificationStaleNonceRejected(t, proxyTwo, fixture, 2, nonceOne) {
		t.Fatal("the first process nonce reached the live replacement proxy")
	}
	evidence.Checks["replacement_rejected_first_nonce"] = true
	evidence.Checks["replacement_child_without_upstream_key"] = qualificationChildEnvironmentExcludes(t, managerTwo, spec.NonceEnvVar, keyTwo, nonceTwo)
	evidence.Audits = append(evidence.Audits, scanQualificationRoots(t, "generation-2-live",
		[]qualificationScanRoot{
			{Kind: "home", Path: homeTwo}, {Kind: "state", Path: stateRoot},
			{Kind: "workspace", Path: workspace}, {Kind: "logs", Path: logsRoot}, {Kind: "tmp", Path: tempRoot},
		}, []string{keyOne, keyTwo, nonceOne, nonceTwo}).Summary())
	stopQualificationManager(t, managerTwo)
	evidence.Checks["replacement_stale_nonce_rejected"] = qualificationStaleNonceRejected(t, proxyTwo, fixture, 2, nonceTwo)
	evidence.Audits = append(evidence.Audits, scanQualificationRoots(t, "generation-2-exit",
		[]qualificationScanRoot{
			{Kind: "home", Path: homeTwo}, {Kind: "state", Path: stateRoot},
			{Kind: "workspace", Path: workspace}, {Kind: "logs", Path: logsRoot}, {Kind: "tmp", Path: tempRoot},
		}, []string{keyOne, keyTwo, nonceOne, nonceTwo}).Summary())
	assertQualificationOverlayCleanup(t, homeTwo)
	evidence.Checks["complete_audits"] = true
}

func qualificationIntent(
	t *testing.T,
	spec proxyQualificationCase,
	owner agentctltypes.Owner,
	routeID string,
) *agentctltypes.Intent {
	t.Helper()
	contract, _ := qualificationRouteSpec(routeID)
	return &agentctltypes.Intent{
		Mode:    agentctltypes.ModeA1Static,
		Adapter: spec.Adapter,
		Owner:   owner,
		Routes: []agentctltypes.Route{{
			ID: routeID, Provider: contract.Provider, AuthKind: contract.AuthKind,
		}},
		Credentials: []agentctltypes.CredentialRef{{
			RouteID: routeID, SecretID: "qualification-secret",
		}},
	}
}

func precreateQualificationStateDirs(t *testing.T, env map[string]string) {
	t.Helper()
	for _, key := range []string{"HOME", "CODEX_HOME", "CLAUDE_CONFIG_DIR", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "PI_CODING_AGENT_DIR"} {
		path := strings.TrimSpace(env[key])
		if path == "" {
			continue
		}
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatalf("create qualification state directory %s: %v", key, err)
		}
	}
}

func qualificationBaseEnvironment() map[string]string {
	allow := map[string]string{}
	for _, key := range []string{
		"PATH", "SYSTEMROOT", "ComSpec", "PATHEXT", "HTTP_PROXY", "HTTPS_PROXY",
		"NO_PROXY", "http_proxy", "https_proxy", "no_proxy", "SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS",
	} {
		if value := os.Getenv(key); value != "" {
			allow[key] = value
		}
	}
	allow["NO_PROXY"] = appendLoopbackNoProxy(allow["NO_PROXY"])
	allow["no_proxy"] = allow["NO_PROXY"]
	return allow
}

func startQualificationManager(
	t *testing.T,
	spec proxyQualificationCase,
	command, workspace, home string,
	stateEnv, allow map[string]string,
	intent *agentctltypes.Intent,
	proxy *llmproxyserver.Server,
	log *logger.Logger,
	nonceObserved func(string),
) *process.Manager {
	t.Helper()
	env := map[string]string{}
	for key, value := range allow {
		env[key] = value
	}
	for key, value := range stateEnv {
		env[key] = value
	}
	env["HOME"] = home
	if err := os.MkdirAll(filepath.Join(home, ".cache"), 0o700); err != nil {
		t.Fatalf("create qualification cache: %v", err)
	}
	env["XDG_CACHE_HOME"] = filepath.Join(home, ".cache")
	args := config.ParseCommand(command)
	cfg := &config.InstanceConfig{
		Protocol:                   spec.Protocol,
		AgentCommand:               command,
		AgentArgs:                  args,
		WorkDir:                    workspace,
		HomeDir:                    home,
		AgentEnv:                   envSlice(env),
		AutoApprovePermissions:     true,
		ShellEnabled:               false,
		LogLevel:                   "error",
		LogFormat:                  "console",
		AgentType:                  spec.AgentID,
		LLMProxy:                   intent,
		LLMProxyNonceObserved:      nonceObserved,
		TaskID:                     "qualification-task",
		SessionID:                  "qualification-session",
		RequiresProcessKill:        true,
		OpenCodeRuntime:            openCodeRuntimeValue(spec),
		OpenCodePluginEnabled:      spec.OpenCodePluginOn,
		AgentBackgroundWorkEnabled: spec.AgentBackgroundWork,
		OpenCodePluginRuntime:      spec.OpenCodePlugin,
	}
	manager := process.NewManager(cfg, log)
	manager.SetLLMProxy(proxy)
	startCtx, startCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer startCancel()
	if _, err := manager.StartWithGeneration(startCtx); err != nil {
		t.Fatalf("start %s qualification process: %v", spec.CaseID, err)
	}
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if manager.Status() != process.StatusStopped {
			_ = manager.Stop(stopCtx)
		}
	})
	return manager
}

func initializeQualificationManager(t *testing.T, manager *process.Manager) adapter.AgentAdapter {
	t.Helper()
	adpt := manager.GetAdapter()
	if adpt == nil {
		t.Fatal("qualification process manager has no adapter")
	}
	if err := adpt.Initialize(context.Background()); err != nil {
		t.Fatalf("initialize qualification adapter: %v", err)
	}
	return adpt
}

func qualificationAvailableModel(adpt adapter.AgentAdapter, prefix string) string {
	stateProvider, ok := adpt.(adapter.SessionModelStateProvider)
	if !ok {
		return ""
	}
	state := stateProvider.GetSessionModelState()
	if state == nil {
		return ""
	}
	for _, model := range state.Models {
		if strings.HasPrefix(model.ModelID, prefix) {
			return model.ModelID
		}
	}
	return ""
}

func selectQualificationModel(t *testing.T, routeID string, adpt adapter.AgentAdapter) {
	t.Helper()
	modelID := ""
	switch routeID {
	case "/opencode/openai":
		modelID = "openai/gpt-4o-mini"
	case "/opencode/anthropic":
		modelID = "anthropic/claude-sonnet-4-5"
	default:
		return
	}
	setter, ok := adpt.(adapter.ModelSettableAdapter)
	if !ok {
		return
	}
	if selected := qualificationAvailableModel(adpt, strings.SplitN(modelID, "/", 2)[0]+"/"); selected != "" {
		modelID = selected
	}
	if err := setter.SetModel(context.Background(), modelID); err != nil {
		t.Fatalf("select qualification model %q: %v", modelID, err)
	}
}

func stopQualificationManager(t *testing.T, manager *process.Manager) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var stopErr error
	for attempt := 0; attempt < 5; attempt++ {
		stopErr = manager.Stop(ctx)
		if stopErr == nil {
			break
		}
		// A second Stop after StatusStopped drains a late reaping goroutine.
		// Persistent failure still fails the qualification.
		time.Sleep(200 * time.Millisecond)
	}
	if stopErr != nil {
		t.Fatalf("stop qualification process: %v", stopErr)
	}
	if manager.Status() != process.StatusStopped {
		t.Fatalf("qualification process status = %s, want stopped", manager.Status())
	}
}

func collectQualificationTurn(
	t *testing.T,
	manager *process.Manager,
	adpt adapter.AgentAdapter,
	fixture *qualificationFixture,
	generation int,
	prompt, expectedMarker string,
	promptGeneration uint64,
) []adapter.AgentEvent {
	t.Helper()
	collector := newQualificationCollector(manager)
	ctx, cancel := context.WithTimeout(context.Background(), qualifyTurnTimeout)
	defer cancel()
	promptDone := make(chan error, 1)
	go func() {
		promptDone <- adpt.Prompt(ctx, prompt, nil, promptGeneration)
	}()
	waitForQualificationText(t, ctx, manager, collector, fixture, generation, expectedMarker)
	select {
	case err := <-promptDone:
		if err != nil {
			t.Fatalf("qualification prompt failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("qualification prompt did not complete: %v", ctx.Err())
	}
	if !collector.waitForComplete(ctx, promptGeneration) {
		t.Fatalf("qualification turn did not report a completion event for prompt generation %d", promptGeneration)
	}
	if fixture.terminalTimedOut(generation) {
		t.Fatalf("qualification turn completed after a terminal gate timeout")
	}
	events := collector.snapshot()
	AssertNoErrors(t, events)
	return events
}

func waitForQualificationText(t *testing.T, ctx context.Context, manager *process.Manager, collector *qualificationCollector, fixture *qualificationFixture, generation int, expectedMarker string) {
	t.Helper()
	deadline := time.NewTimer(qualifyTurnTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if strings.Contains(qualificationEventText(collector.snapshot()), expectedMarker) {
			fixture.releaseTerminal(generation)
			return
		}
		select {
		case <-collector.signal:
		case <-ticker.C:
		case <-deadline.C:
			fixture.abortTerminal(generation)
			t.Logf("agent stderr: %s", manager.GetRecentStderr())
			snapshot := collector.snapshot()
			t.Logf("qualification events: %d", len(snapshot))
			for index, event := range snapshot {
				if index >= 20 {
					break
				}
				t.Logf("event[%d] type=%s text=%q generation=%d error=%q", index, event.Type, event.Text, event.PromptGeneration, event.Error)
			}
			t.Fatalf("qualification turn produced no %q text update before the terminal event", expectedMarker)
		case <-ctx.Done():
			fixture.abortTerminal(generation)
			t.Fatalf("wait for qualification text update: %v", ctx.Err())
		}
	}
}

type qualificationCollector struct {
	mu     sync.Mutex
	events []adapter.AgentEvent
	signal chan struct{}
}

func newQualificationCollector(manager *process.Manager) *qualificationCollector {
	collector := &qualificationCollector{signal: make(chan struct{}, 1)}
	updates := manager.GetUpdates()
	go func() {
		for event := range updates {
			collector.mu.Lock()
			collector.events = append(collector.events, event)
			collector.mu.Unlock()
			select {
			case collector.signal <- struct{}{}:
			default:
			}
		}
	}()
	return collector
}

func (c *qualificationCollector) snapshot() []adapter.AgentEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]adapter.AgentEvent(nil), c.events...)
}

var qualificationCompletionTimeout = 4 * time.Minute

func (c *qualificationCollector) waitForComplete(ctx context.Context, generation uint64) bool {
	deadline := time.NewTimer(qualificationCompletionTimeout)
	defer deadline.Stop()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if qualificationEventsComplete(c.snapshot(), generation) {
			return true
		}
		select {
		case <-c.signal:
		case <-ticker.C:
		case <-deadline.C:
			return false
		case <-ctx.Done():
			return false
		}
	}
}

func qualificationEventsComplete(events []adapter.AgentEvent, generation uint64) bool {
	for _, event := range events {
		if event.Type == adapter.EventTypeComplete && (event.PromptGeneration == generation || generation == 0) {
			return true
		}
	}
	return false
}

func qualificationEventText(events []adapter.AgentEvent) string {
	var text strings.Builder
	for _, event := range events {
		if event.Type == adapter.EventTypeMessageChunk {
			text.WriteString(event.Text)
		}
	}
	return text.String()
}

func qualificationStaleNonceRejected(t *testing.T, proxy *llmproxyserver.Server, fixture *qualificationFixture, generation int, nonce string) bool {
	t.Helper()
	if strings.TrimSpace(nonce) == "" {
		t.Fatal("sentinel proxy generation did not mint a nonce")
	}
	before := len(fixture.generationRequests(generation))
	if status := qualificationProxyStatus(proxy, "/openai", nonce); status != http.StatusUnauthorized {
		t.Fatalf("superseded nonce status = %d, want 401", status)
	}
	if got := len(fixture.generationRequests(generation)); got != before {
		t.Fatal("a superseded nonce reached the upstream fixture")
	}
	return true
}

func qualificationProxyStatus(proxy *llmproxyserver.Server, routeID, nonce string) int {
	req, err := http.NewRequest(http.MethodPost, proxy.Endpoint()+routeID+"/responses", strings.NewReader(`{}`))
	if err != nil {
		return 0
	}
	req.Header.Set("Authorization", "Bearer "+nonce)
	resp, err := qualificationHTTPClient().Do(req)
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func qualificationAssertUpstream(
	t *testing.T,
	contract qualificationRouteContract,
	request qualificationFixtureRequest,
	upstreamKey, nonce, generationLabel string,
) {
	t.Helper()
	if nonce != "" && (strings.Contains(request.AuthHeader, nonce) ||
		strings.Contains(request.APIKey, nonce) || strings.Contains(request.GoogleKey, nonce) ||
		strings.Contains(string(request.Body), nonce)) {
		t.Fatalf("%s generation Hop 1 nonce reached the upstream fixture", generationLabel)
	}
	switch contract.AuthKind {
	case agentctltypes.AuthXAPIKey:
		if request.APIKey != upstreamKey || request.AuthHeader != "" || request.GoogleKey != "" {
			t.Fatalf("%s upstream auth does not match x_api_key", generationLabel)
		}
	case agentctltypes.AuthGoogleAPIKey:
		if request.GoogleKey != upstreamKey || request.AuthHeader != "" || request.APIKey != "" {
			t.Fatalf("%s upstream auth does not match x_goog_api_key", generationLabel)
		}
	default:
		if request.AuthHeader != "Bearer "+upstreamKey || request.APIKey != "" || request.GoogleKey != "" {
			t.Fatalf("%s upstream auth does not match bearer", generationLabel)
		}
	}
	switch {
	case strings.HasSuffix(request.Path, "/models") ||
		(request.Method == "GET" && strings.HasSuffix(request.Path, "/responses")):
		if request.Method != "GET" {
			t.Fatalf("%s discovery method = %s, want GET", generationLabel, request.Method)
		}
	case qualificationRequiresModel(request.Method, request.Path) && request.Model == "":
		t.Fatalf("%s upstream completion request omitted the provider model (path=%s method=%s body=%s)",
			generationLabel, request.Path, request.Method,
			strings.ReplaceAll(string(request.Body), nonce, "<nonce>")[:minInt(len(request.Body), 400)])
	case request.Method != "POST":
		t.Fatalf("%s upstream request method = %s, want POST", generationLabel, request.Method)
	}
	if !qualificationPathMatches(contract, request.Path) {
		t.Fatalf("%s upstream path %q does not match route %q", generationLabel, request.Path, contract.ID)
	}
}

func qualificationPathMatches(contract qualificationRouteContract, path string) bool {
	if path == contract.BasePath+"/v1/models" || path == contract.BasePath+"/v1/messages/count_tokens" {
		return true
	}
	switch contract.ID {
	case "/openai", "/gateway/qualification":
		return path == contract.BasePath+"/v1/responses" || path == contract.BasePath+"/v1/chat/completions"
	case "/anthropic":
		return path == "/v1/messages"
	case "/opencode/openai":
		return path == "/v1/responses" || path == "/v1/chat/completions"
	case "/opencode/anthropic":
		return path == "/v1/messages"
	default:
		return false
	}
}

func qualificationChildEnvironmentExcludes(t *testing.T, manager *process.Manager, nonceEnv, upstreamKey, nonce string) bool {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Fatalf("child environment inspection requires Linux, got %s", runtime.GOOS)
	}
	pid := manager.AgentPID()
	if pid <= 0 {
		t.Fatal("qualification agent PID is unavailable")
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	if err != nil {
		t.Fatalf("read qualification child environment: %v", err)
	}
	if bytes.Contains(data, []byte(upstreamKey)) {
		t.Fatal("upstream credential is present in the child process environment")
	}
	if nonceEnv == "" {
		if bytes.Contains(data, []byte(nonce)) {
			t.Fatal("Codex ACP exposed the Hop 1 nonce in the child process environment")
		}
		return true
	}
	found := false
	for _, entry := range strings.Split(string(data), "\x00") {
		if strings.HasPrefix(entry, nonceEnv+"=") {
			found = true
			if strings.TrimPrefix(entry, nonceEnv+"=") != nonce {
				t.Fatalf("%s does not carry the actual Hop 1 nonce", nonceEnv)
			}
		}
	}
	if !found {
		t.Fatalf("qualification child environment is missing %s", nonceEnv)
	}
	return true
}

func scanQualificationRoots(t *testing.T, stage string, roots []qualificationScanRoot, secrets []string) *qualificationScanReport {
	t.Helper()
	report, err := newQualificationScanner(roots, secrets).scan(stage)
	if err != nil {
		if report != nil {
			t.Logf("audit unreadable=%v escaped=%v", report.Unreadable, report.Escaped)
			for index, match := range report.Matches {
				if index >= 5 {
					break
				}
				t.Logf("audit match kind=%s path=%s finding=%s table=%s", match.Kind, match.Path, match.Finding, match.SQLiteTable)
			}
		}
		t.Fatalf("qualification audit %s failed: %v", stage, err)
	}
	requireCleanQualificationScan(t, report)
	return report
}

func assertQualificationOverlayCleanup(t *testing.T, home string) {
	t.Helper()
	var leftovers []string
	_ = filepath.WalkDir(home, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() && (strings.HasPrefix(entry.Name(), ".kandev-llm-proxy-") || entry.Name() == "llm-proxy") {
			children, readErr := os.ReadDir(path)
			if readErr == nil && len(children) > 0 {
				leftovers = append(leftovers, entry.Name())
			}
		}
		return nil
	})
	if len(leftovers) > 0 {
		t.Fatalf("proxy overlay directories remained after process exit: %v", leftovers)
	}
}

func qualificationLogger(t *testing.T) *logger.Logger {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console", OutputPath: "stderr"})
	if err != nil {
		t.Fatalf("create qualification logger: %v", err)
	}
	return log
}

func envSlice(values map[string]string) []string {
	env := make([]string, 0, len(values))
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}

func qualificationEvidencePath(base, caseID, routeID string) string {
	if base == "" {
		return ""
	}
	info, err := os.Stat(base)
	if (err == nil && info.IsDir()) || strings.HasSuffix(base, string(os.PathSeparator)) {
		name := caseID + "-" + strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
				return r
			default:
				return '_'
			}
		}, routeID) + ".json"
		return filepath.Join(base, name)
	}
	return base
}

func writeQualificationEvidence(path string, evidence proxyQualificationEvidence) {
	if path == "" {
		return
	}
	data, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	_ = os.WriteFile(path, append(data, '\n'), 0o600)
}

func sanitizeQualificationFailure(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 400 {
		value = value[:400]
	}
	return value
}

func runtimeGOOS() string   { return runtime.GOOS }
func runtimeGOARCH() string { return runtime.GOARCH }

func openCodeRuntimeValue(spec proxyQualificationCase) commonopencode.Runtime {
	if spec.OpenCodeRuntime == nil {
		return commonopencode.Runtime{}
	}
	return *spec.OpenCodeRuntime
}

// qualificationStagedSpec binds the declared OpenCode runtime and plugin to
// the catalogue candidate the runner actually installed.
func qualificationStagedSpec(spec proxyQualificationCase) proxyQualificationCase {
	version := strings.TrimSpace(os.Getenv(qualifyCaseVersionEnv))
	if version == "" {
		return spec
	}
	if spec.OpenCodeRuntime != nil {
		runtime := *spec.OpenCodeRuntime
		runtime.Version = version
		spec.OpenCodeRuntime = &runtime
	}
	if spec.OpenCodePlugin != nil {
		plugin := *spec.OpenCodePlugin
		plugin.Version = version
		spec.OpenCodePlugin = &plugin
	}
	return spec
}

func TestQualificationStagedSpecUsesCandidateVersion(t *testing.T) {
	t.Setenv(qualifyCaseVersionEnv, "2.4.5")
	spec := qualificationStagedSpec(proxyQualificationCase{
		OpenCodeRuntime: &commonopencode.Runtime{Family: commonopencode.FamilyV2, Source: commonopencode.SourceManaged, Version: "2.4.2"},
		OpenCodePlugin:  &agenttypes.OpenCodePluginRuntime{Family: "v2", Version: "2.4.2"},
	})
	if spec.OpenCodeRuntime.Version != "2.4.5" || spec.OpenCodePlugin.Version != "2.4.5" {
		t.Fatalf("staged versions = %q/%q", spec.OpenCodeRuntime.Version, spec.OpenCodePlugin.Version)
	}
}
