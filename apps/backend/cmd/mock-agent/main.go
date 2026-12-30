// Package main implements a mock agent binary that speaks the ACP
// (Agent Client Protocol) over stdin/stdout. It generates simulated
// responses for rapid feature testing and e2e web app tests.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
)

// Advertised model ids. mock-slow is a delay tier (see delayRange) that E2E
// fixtures select for slow responses; it must be advertised for the
// no-silent-model-fallback strict policy to accept it.
const (
	modelConfigID       = "model"
	modelFast           = "mock-fast"
	modelSmart          = "mock-smart"
	modelSlow           = "mock-slow"
	modelUnique         = "opus[1m]"
	modelAmbiguousFirst = "opus[270k]"
	modelAmbiguousLast  = "opus[1m, fast]"
	reasoningEffortLow  = "low"
	reasoningEffortMed  = "medium"
	reasoningEffortHigh = "high"
	mockDefaultMode     = "default"
	mockPlanMode        = "plan-mock"
)

// logOutput is the writer for log messages (stderr). Tests can override this.
var logOutput io.Writer = os.Stderr

// mcpServerDef describes an MCP server endpoint parsed from --mcp-config.
type mcpServerDef struct {
	URL  string `json:"url"`
	Type string `json:"type"`
}

// mcpServers holds MCP server definitions from --mcp-config.
var mcpServers map[string]mcpServerDef

// mockAgent implements the acp.Agent interface for the mock agent.
type mockAgent struct {
	conn                               sessionUpdater
	rawOut                             *serializedACPWriter
	model                              string
	catalogFixture                     *acp.NewSessionResponse
	copilotNativeSubscribed            bool
	copilotSkillBudgetSubscribed       bool
	clientSupportsCompaction           bool
	clientSupportsSessionNotices       bool
	clientSupportsOpenCodeChildUpdates bool
	sessions                           map[acp.SessionId]bool
	promptCancels                      map[acp.SessionId]context.CancelFunc
	promptCancelHolds                  map[acp.SessionId]chan struct{}
	detachedWork                       map[acp.SessionId]map[*mockDetachedWork]struct{}
	sessionMCPServers                  map[acp.SessionId]map[string]mcpServerDef
	sessionConfig                      map[acp.SessionId][]acp.SessionConfigOption
	sessionModes                       map[acp.SessionId]acp.SessionModeId
	commandsEmitted                    map[acp.SessionId]bool
	copilotInterruptionRecoveryPending map[acp.SessionId]bool
	dynamicFallbackCounterSessions     map[acp.SessionId]acp.SessionId
	promptSuggestionSessions           map[acp.SessionId]bool
	startupModelWarningEmitted         map[acp.SessionId]bool
	startupModelWarningResumed         map[acp.SessionId]bool
	nextSessionID                      uint64
	mu                                 sync.Mutex
}

var _ acp.Agent = (*mockAgent)(nil)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "--provider-workload-worker" {
		waitForProviderWorkloadRelease(os.Args[2])
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--delivery-journal-fixture" {
		if err := runDeliveryJournalFixture(os.Args[2], os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--profile-probe-wrapper" {
		os.Exit(runProfileProbeWrapper(os.Args[2:], os.Getenv(profileProbeEvidenceEnv)))
	}
	recordProfileProbeChildEvidence(os.Args, os.Getenv(profileProbeEvidenceEnv))
	// Vendor-CLI shaped entry points (`--version`, `app-server`) that the hostcli package drives in E2E.
	if runHostCLICommand(os.Args[1:], os.Stdin, os.Stdout) {
		return
	}
	model := parseModelFlag()

	// TUI mode: simple terminal UI for passthrough/PTY testing
	if parseTUIFlag() {
		resumeID := parseResumeFlag()
		resumed := resumeID != "" || parseContinueFlag()
		// --fail-on-resume simulates the real Claude CLI's "No conversation
		// found to continue" behaviour: when invoked with -c / --resume but
		// the local conversation history is gone, the CLI prints the error
		// and exits 1. Used by e2e tests to drive the lifecycle manager's
		// resume-fallback path.
		if resumed && parseFailOnResumeFlag() {
			fmt.Print("\033[38;2;255;107;128mNo conversation found to continue\033[39m\r\n")
			os.Exit(1)
		}
		runTUI(model, parsePromptFlag(), resumed)
		return
	}

	mcpServers = parseMCPConfigFlag()
	defer closeMCPClients()

	version, input := inspectMockACPVersion(os.Stdin)
	if version == 2 {
		runACPPreviewFixture(input, os.Stdout, model)
		return
	}
	ag := &mockAgent{
		model:                          model,
		sessions:                       make(map[acp.SessionId]bool),
		promptCancels:                  make(map[acp.SessionId]context.CancelFunc),
		promptCancelHolds:              make(map[acp.SessionId]chan struct{}),
		sessionMCPServers:              make(map[acp.SessionId]map[string]mcpServerDef),
		sessionConfig:                  make(map[acp.SessionId][]acp.SessionConfigOption),
		sessionModes:                   make(map[acp.SessionId]acp.SessionModeId),
		commandsEmitted:                make(map[acp.SessionId]bool),
		dynamicFallbackCounterSessions: make(map[acp.SessionId]acp.SessionId),
	}
	rawOut := newSerializedACPWriter(os.Stdout)
	ag.rawOut = rawOut
	asc := acp.NewAgentSideConnection(ag, rawOut, input)
	ag.conn = asc

	<-asc.Done()
}

// Initialize handles the ACP initialize request, returning agent capabilities.
//
// The `_meta.claudeCode` advertisement mirrors what
// `@agentclientprotocol/claude-agent-acp` sends. It is set deliberately rather
// than special-casing the mock downstream: prompt handoff and mid-turn steering
// are gated on the negotiated prompt-queueing advertisement, and native
// suggestions are gated on the explicit suggestion declaration, so the mock must
// earn each independently the same way a real bridge does or E2E would prove
// nothing about either gate.
func (a *mockAgent) Initialize(ctx context.Context, req acp.InitializeRequest) (acp.InitializeResponse, error) {
	a.mu.Lock()
	a.clientSupportsCompaction = req.ClientCapabilities.Session != nil &&
		req.ClientCapabilities.Session.Compaction != nil
	a.clientSupportsSessionNotices = req.ClientCapabilities.Session != nil &&
		req.ClientCapabilities.Session.Notices != nil
	a.copilotNativeSubscribed = copilotNativeSubscriptionRequested(req.ClientCapabilities)
	a.copilotSkillBudgetSubscribed = copilotSkillBudgetSubscriptionRequested(req.ClientCapabilities)
	a.clientSupportsOpenCodeChildUpdates = req.ClientCapabilities.Meta["opencode/child-session-updates"] == true
	a.mu.Unlock()
	traceACP("initialize", "", nil)
	if err := stallInitializeOnce(ctx); err != nil {
		return acp.InitializeResponse{}, err
	}
	if marker := os.Getenv("E2E_MOCK_AGENT_INITIALIZE_RELEASE_FILE"); marker != "" {
		if err := waitForScriptFile(ctx, marker); err != nil {
			return acp.InitializeResponse{}, err
		}
	} else if delay := parseInitializeDelay(); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return acp.InitializeResponse{}, ctx.Err()
		case <-timer.C:
		}
	}
	if strings.EqualFold(strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_FAIL_INITIALIZE")), "true") {
		return acp.InitializeResponse{}, errors.New("mock ACP initialization failed by E2E fixture")
	}
	if err := a.loadCatalogFixture(); err != nil {
		return acp.InitializeResponse{}, err
	}
	agentInfo := mockClaudeBridgeAgentInfo()
	var meta map[string]any
	if copilotNativeFixtureEnabled() || copilotSkillBudgetFixtureEnabled() {
		agentInfo = &acp.Implementation{Name: "GitHub Copilot CLI", Version: "1.0.123"}
	} else {
		meta = mockClaudeCodeMeta()
	}
	var goalMeta map[string]any
	if agentInfo == nil && requestsAirGoals(req.ClientCapabilities.Meta) {
		agentInfo = &acp.Implementation{Name: "mock-agent", Version: "1.0.0"}
		goalMeta = airGoalMeta(map[string]any{"version": 1, "controlMethod": "_session/goal", "actions": []string{"set", "clear"}})
	}
	response := acp.InitializeResponse{
		Meta:            goalMeta,
		ProtocolVersion: acp.ProtocolVersionNumber,
		AgentInfo:       agentInfo,
		AgentCapabilities: acp.AgentCapabilities{
			LoadSession: mockAgentLoadSessionEnabled(),
			PromptCapabilities: acp.PromptCapabilities{
				Image: true,
			},
			McpCapabilities: acp.McpCapabilities{Sse: true},
			SessionCapabilities: acp.SessionCapabilities{
				Resume:                mockResumeCapability(),
				AdditionalDirectories: &acp.SessionAdditionalDirectoriesCapabilities{},
				Close:                 &acp.SessionCloseCapabilities{},
			},
			Meta: meta,
		},
	}
	if catalogProbeRequested(req) {
		traceACP("catalog_probe", "", nil)
		response.Meta = map[string]any{sessioncatalog.MockCatalogProbeMetaKey: a.catalogProbeDiscovery()}
	}
	return response, nil
}

// mockClaudeCodeMeta advertises the two independent Claude contracts the mock
// implements. Suggestions are declared explicitly instead of being inferred from
// the queueing namespace, so E2E exercises the adapter's evidence rule.
func mockClaudeCodeMeta() map[string]any {
	claudeCode := map[string]any{"promptSuggestions": mockPromptSuggestionsEnabled()}
	if mockPromptQueueingEnabled() {
		claudeCode["promptQueueing"] = true
	}
	return map[string]any{"claudeCode": claudeCode}
}

func mockPromptQueueingEnabled() bool {
	return strings.ToLower(strings.TrimSpace(os.Getenv("KANDEV_MOCK_AGENT_PROMPT_QUEUEING"))) != "false"
}

func mockPromptSuggestionsEnabled() bool {
	return strings.ToLower(strings.TrimSpace(os.Getenv("KANDEV_MOCK_AGENT_PROMPT_SUGGESTIONS"))) != "false"
}

// NewSession creates a new conversation session.
// MCP servers from the ACP request are registered so callMCPTool can use them.
// The Modes field and the model-shaped entry in ConfigOptions advertise
// available capabilities so the host utility capability probe can populate
// them in the cache — this is what makes the utility-agents settings page
// show model and mode options for mock-agent in E2E, and lets profile-mode
// tests select a non-default mode.
func (a *mockAgent) NewSession(ctx context.Context, req acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	configOptions := a.catalogConfigOptions(modelFast)
	// Register MCP servers from the ACP session request (SSE servers). Keep the
	// returned definitions on this session. The process may host multiple ACP
	// sessions, and the global registry alone would route calls to the last URL.
	sessionMCPServers := registerACPMcpServers(req.McpServers)

	a.mu.Lock()
	a.nextSessionID++
	sid := acp.SessionId(fmt.Sprintf("mock-session-%d-%d", os.Getpid(), a.nextSessionID))
	traceACP("session_new", string(sid), nil)
	a.sessions[sid] = true
	if a.sessionModes == nil {
		a.sessionModes = make(map[acp.SessionId]acp.SessionModeId)
	}
	a.sessionModes[sid] = mockDefaultMode
	if a.sessionConfig == nil {
		a.sessionConfig = make(map[acp.SessionId][]acp.SessionConfigOption)
	}
	a.sessionConfig[sid] = configOptions
	if a.sessionMCPServers == nil {
		a.sessionMCPServers = make(map[acp.SessionId]map[string]mcpServerDef)
	}
	a.sessionMCPServers[sid] = cloneMCPServerDefs(sessionMCPServers)
	a.mu.Unlock()
	a.recordPromptSuggestionRequest(sid, req.Meta)

	primeKandevMCPToolCatalog(ctx)
	// Emit available commands asynchronously after the session/new response
	// flushes. Real ACP agents (OpenCode, Claude) emit available_commands_update
	// here, which lets clients populate slash menus before the first prompt.
	if a.conn != nil {
		if err := a.emitCopilotSkillBudgetStartupPair(sid); err != nil {
			return acp.NewSessionResponse{}, err
		}
		if err := a.emitSessionNoticeFixture(ctx, sid); err != nil {
			return acp.NewSessionResponse{}, err
		}
		go a.emitAvailableCommandsAfterDelay(sid)
		go a.emitCopilotManagedPluginsWarningsAfterDelay(sid)
	}

	return acp.NewSessionResponse{
		SessionId:     sid,
		Modes:         a.catalogModes(mockDefaultMode),
		ConfigOptions: cloneSessionConfigOptions(configOptions),
	}, nil
}

// Logout terminates the current authenticated session. The mock agent has no
// persistent auth state so this is a no-op.
func (a *mockAgent) Logout(_ context.Context, _ acp.LogoutRequest) (acp.LogoutResponse, error) {
	return acp.LogoutResponse{}, nil
}

// mockSessionModes returns the mock agent's advertised session-mode list for
// ACP session responses. The "default" mode is current; "plan-mock" is an
// alternative used by tests that need to verify a non-default profile mode
// propagates from the agent profile through to a new task session.
func mockSessionModes(current acp.SessionModeId) *acp.SessionModeState {
	defaultDesc := "Default mock mode"
	planDesc := "Plan-style mock mode for testing"
	return &acp.SessionModeState{
		CurrentModeId: current,
		AvailableModes: []acp.SessionMode{
			{Id: mockDefaultMode, Name: "Default", Description: &defaultDesc},
			{Id: mockPlanMode, Name: "Plan Mock", Description: &planDesc},
		},
	}
}

func mockSessionConfigOptions() []acp.SessionConfigOption {
	return mockSessionConfigOptionsForModel("mock-fast")
}

func mockSessionConfigOptionsForModel(model string) []acp.SessionConfigOption {
	if os.Getenv("KANDEV_MOCK_PI_THINKING") == "true" {
		return mockPiThinkingOptions(model)
	}
	modelCat := acp.SessionConfigOptionCategoryModel
	modeCat := acp.SessionConfigOptionCategoryMode
	thoughtCat := acp.SessionConfigOptionCategoryThoughtLevel
	effortID := acp.SessionConfigId("effort")
	effortName := "Effort"
	effortDescription := "Controls how much reasoning the mock model uses"
	effortValue := acp.SessionConfigValueId(reasoningEffortMed)
	effortOptions := acp.SessionConfigSelectOptionsUngrouped{
		{Value: reasoningEffortLow, Name: "Low", Description: ptr("Faster responses with less reasoning")},
		{Value: reasoningEffortMed, Name: "Medium", Description: ptr("Balanced speed and reasoning")},
		{Value: reasoningEffortHigh, Name: "High", Description: ptr("More reasoning for complex tasks")},
	}
	if model == modelSmart {
		effortDescription = "Controls the reasoning depth for the smart mock model"
		effortValue = reasoningEffortHigh
		effortOptions = acp.SessionConfigSelectOptionsUngrouped{
			{Value: reasoningEffortLow, Name: "Low", Description: ptr("Use less reasoning")},
			{Value: reasoningEffortHigh, Name: "High", Description: ptr("Use deeper reasoning")},
			{Value: "max", Name: "Max", Description: ptr("Use maximum reasoning")},
		}
	}
	modelOptions := acp.SessionConfigSelectOptionsUngrouped{
		{Value: modelFast, Name: "Mock Fast", Description: ptr("Fast mock model for testing")},
		{Value: modelSmart, Name: "Mock Smart", Description: ptr("Smart mock model for testing")},
		// E2E fixtures use "mock-slow" for the slow-response delay tier.
		// It must be advertised so the no-silent-model-fallback strict
		// policy (which fails session start when the profile model is
		// absent from the advertised list) does not reject it.
		{Value: modelSlow, Name: "Mock Slow", Description: ptr("Slow mock model for testing")},
	}
	modelOptions = append(modelOptions, mockModelVariationOptions()...)
	modelOptions = append(modelOptions, mockProfileModelOptions()...)
	return []acp.SessionConfigOption{
		{Select: &acp.SessionConfigOptionSelect{
			Category:     &modelCat,
			CurrentValue: acp.SessionConfigValueId(model),
			Id:           modelConfigID,
			Name:         "Model",
			Options:      acp.SessionConfigSelectOptions{Ungrouped: &modelOptions},
			Type:         "select",
		}},
		{Select: &acp.SessionConfigOptionSelect{
			Category:     &modeCat,
			CurrentValue: mockDefaultMode,
			Id:           "mode",
			Name:         "Mode",
			Options: acp.SessionConfigSelectOptions{Ungrouped: &acp.SessionConfigSelectOptionsUngrouped{
				{Value: mockDefaultMode, Name: "Default", Description: ptr("Default mock mode")},
				{Value: mockPlanMode, Name: "Plan Mock", Description: ptr("Plan-style mock mode for testing")},
			}},
			Type: "select",
		}},
		{Select: &acp.SessionConfigOptionSelect{
			Category:     &thoughtCat,
			CurrentValue: effortValue,
			Id:           effortID,
			Name:         effortName,
			Description:  ptr(effortDescription),
			Options:      acp.SessionConfigSelectOptions{Ungrouped: &effortOptions},
			Type:         "select",
		}},
	}
}

func mockProfileModelOptions() []acp.SessionConfigSelectOption {
	options := make([]acp.SessionConfigSelectOption, 0, 2)
	if component := profileModelComponent(os.Getenv("MOCK_AGENT_PROFILE_CATALOG")); component != "" {
		options = append(options, acp.SessionConfigSelectOption{
			Value: acp.SessionConfigValueId("profile-env-" + component),
			Name:  "Profile env " + component,
		})
	}
	if component := profileModelComponent(profileCatalogFlag(os.Args)); component != "" {
		options = append(options, acp.SessionConfigSelectOption{
			Value: acp.SessionConfigValueId("profile-cli-" + component),
			Name:  "Profile CLI " + component,
		})
	}
	return options
}

func profileCatalogFlag(args []string) string {
	for index := 1; index < len(args); index++ {
		if value, found := strings.CutPrefix(args[index], "--profile-catalog="); found {
			return value
		}
		if args[index] == "--profile-catalog" && index+1 < len(args) {
			return args[index+1]
		}
	}
	return ""
}

func profileModelComponent(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var result strings.Builder
	for _, char := range value {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-' {
			result.WriteRune(char)
		}
	}
	return strings.Trim(result.String(), "-")
}

func mockModelVariationOptions() []acp.SessionConfigSelectOption {
	catalog := strings.ToLower(strings.TrimSpace(os.Getenv("MOCK_AGENT_MODEL_CATALOG")))
	if catalog == "ambiguous" {
		return []acp.SessionConfigSelectOption{
			{Value: modelAmbiguousFirst, Name: "Opus (270k)", Description: ptr("Ambiguous variation fixture")},
			{Value: modelAmbiguousLast, Name: "Opus (1m, fast)", Description: ptr("Ambiguous variation fixture")},
		}
	}
	if catalog == "unique" || (catalog == "" && strings.EqualFold(os.Getenv("KANDEV_E2E_MOCK"), "true")) {
		return []acp.SessionConfigSelectOption{
			{Value: modelUnique, Name: "Opus (1m)", Description: ptr("Unique variation fixture")},
		}
	}
	return nil
}

func cloneSessionConfigOptions(options []acp.SessionConfigOption) []acp.SessionConfigOption {
	cloned := make([]acp.SessionConfigOption, len(options))
	copy(cloned, options)
	for i := range cloned {
		if options[i].Select == nil {
			continue
		}
		selectOption := *options[i].Select
		cloned[i].Select = &selectOption
	}
	return cloned
}

func ptr(s string) *string {
	return &s
}

// LoadSession restores a previous session for resume.
// When --fail-on-resume is set, exit before completing the load — LoadSession
// is only reached on resume, so no resumed-guard is needed here (unlike TUI).
func (a *mockAgent) LoadSession(ctx context.Context, req acp.LoadSessionRequest) (acp.LoadSessionResponse, error) {
	traceACP("session_load", string(req.SessionId), nil)
	traceACP("resume", string(req.SessionId), nil)
	if err := mockContinuationRestoreFailure(req.SessionId); err != nil {
		return acp.LoadSessionResponse{}, err
	}
	if mockMCPStartupReportEnabled() {
		if err := a.emitMCPStartupReport(ctx, req.SessionId); err != nil {
			return acp.LoadSessionResponse{}, err
		}
	}
	if parseFailOnResumeFlag() {
		_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: refusing resume for session %s (--fail-on-resume), exiting 1\n", os.Getpid(), req.SessionId)
		os.Exit(1)
	}
	if delay := parseResumeDelayFlag(); delay > 0 {
		_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: delaying resume for session %s by %s\n", os.Getpid(), req.SessionId, delay)
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return acp.LoadSessionResponse{}, ctx.Err()
		}
	}
	sessionMCPServers := registerACPMcpServers(req.McpServers)
	a.recordPromptSuggestionRequest(req.SessionId, req.Meta)
	a.mu.Lock()
	if a.sessions == nil {
		a.sessions = make(map[acp.SessionId]bool)
	}
	if a.sessionConfig == nil {
		a.sessionConfig = make(map[acp.SessionId][]acp.SessionConfigOption)
	}
	if a.commandsEmitted == nil {
		a.commandsEmitted = make(map[acp.SessionId]bool)
	}
	if a.sessionMCPServers == nil {
		a.sessionMCPServers = make(map[acp.SessionId]map[string]mcpServerDef)
	}
	a.sessions[req.SessionId] = true
	if a.startupModelWarningResumed == nil {
		a.startupModelWarningResumed = make(map[acp.SessionId]bool)
	}
	a.startupModelWarningResumed[req.SessionId] = true
	a.sessionMCPServers[req.SessionId] = cloneMCPServerDefs(sessionMCPServers)
	configOptions, ok := a.sessionConfig[req.SessionId]
	if !ok {
		a.sessionConfig[req.SessionId] = a.catalogConfigOptions(modelFast)
		configOptions = a.sessionConfig[req.SessionId]
	}
	responseConfigOptions := cloneSessionConfigOptions(configOptions)
	currentMode := a.sessionModes[req.SessionId]
	if currentMode == "" {
		currentMode = mockDefaultMode
	}
	// Reset emit state so the resume re-advertises commands (matches real
	// agents which re-emit on session/load).
	delete(a.commandsEmitted, req.SessionId)
	a.mu.Unlock()
	_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: resumed session %s\n", os.Getpid(), req.SessionId)

	// Re-emit available commands after the session/load response flushes.
	if mockAgentConnectDuringLoad() {
		primeKandevMCPToolCatalog(ctx)
	}
	go a.emitAvailableCommandsAfterDelay(req.SessionId)
	if err := a.emitCopilotInterruptionReplay(ctx, req.SessionId); err != nil {
		return acp.LoadSessionResponse{}, err
	}

	return acp.LoadSessionResponse{
		ConfigOptions: responseConfigOptions,
		Modes:         a.catalogModes(currentMode),
	}, nil
}

func mockMCPStartupReportEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_MCP_STARTUP_REPORT")), "true")
}

func mockAgentConnectDuringLoad() bool {
	value := strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_CONNECT_DURING_LOAD"))
	return value == "" || (!strings.EqualFold(value, "false") && value != "0")
}

func mockAgentLoadSessionEnabled() bool {
	return !strings.EqualFold(strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_DISABLE_SESSION_LOAD")), "true")
}

func (a *mockAgent) emitMCPStartupReport(ctx context.Context, sessionID acp.SessionId) error {
	return a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: sessionID,
		Update: acp.SessionUpdate{
			ToolCall: &acp.SessionUpdateToolCall{
				ToolCallId: "mcp_startup.e2e-server.550e8400-e29b-41d4-a716-446655440000",
				Title:      "mcp__e2e-server__startup",
				Kind:       acp.ToolKindOther,
				Status:     acp.ToolCallStatusFailed,
				Content: []acp.ToolCallContent{{
					Content: &acp.ToolCallContentContent{
						Type:    "content",
						Content: acp.ContentBlock{Text: &acp.ContentBlockText{Type: "text", Text: "MCP server `e2e-server` failed to start: e2e startup report"}},
					},
				}},
			},
		},
	})
}

// Prompt processes a user message and streams responses via SessionUpdate.
func (a *mockAgent) Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	promptCtx, cancelPrompt := context.WithCancel(ctx)
	prompt := extractPromptText(req.Prompt)
	promptBlocks, _ := json.Marshal(summarizeACPPromptBlocks(req.Prompt))
	traceACP("prompt", string(req.SessionId), map[string]string{
		"prompt":        prompt,
		"prompt_blocks": string(promptBlocks),
	})
	acceptanceMarker, cancelHoldPrompt := cancelHoldAcceptanceMarker(prompt)
	var cancelHold chan struct{}
	if cancelHoldPrompt {
		cancelHold = make(chan struct{})
	}
	a.mu.Lock()
	if a.promptCancels == nil {
		a.promptCancels = make(map[acp.SessionId]context.CancelFunc)
	}
	if a.promptCancelHolds == nil {
		a.promptCancelHolds = make(map[acp.SessionId]chan struct{})
	}
	a.promptCancels[req.SessionId] = cancelPrompt
	if cancelHold != nil {
		a.promptCancelHolds[req.SessionId] = cancelHold
	}
	a.mu.Unlock()
	defer func() {
		cancelPrompt()
		a.mu.Lock()
		delete(a.promptCancels, req.SessionId)
		delete(a.promptCancelHolds, req.SessionId)
		a.mu.Unlock()
	}()

	if resp, err, handled := a.handleCopilotNativeFixture(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	if resp, err, handled := a.handleCopilotManagedPluginsFixture(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	if resp, err, handled := a.handleCopilotSkillBudgetFixture(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	if resp, err, handled := a.handleCopilotInterruptionFixture(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	if resp, err, handled := a.handleCopilotBackgroundShellFixture(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	a.emitAvailableCommandsOnce(promptCtx, req.SessionId)
	if handled, commandErr := a.handleConfigurationCommandFeedback(promptCtx, req.SessionId, prompt); handled {
		return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, commandErr
	}
	if cancelHold != nil {
		if acceptanceMarker != "" {
			// The newline flushes the acceptance marker through lifecycle message buffering before the hold.
			(&emitter{ctx: promptCtx, conn: a.conn, sid: req.SessionId}).text(acceptanceMarker + "\n")
		}
		<-cancelHold
		if release := os.Getenv("E2E_MOCK_AGENT_CANCEL_RELEASE_FILE"); release != "" {
			if err := waitForCancelHoldRelease(release); err != nil {
				return acp.PromptResponse{}, err
			}
		} else {
			time.Sleep(mockCancelHoldDuration())
		}
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	}
	if resp, err, handled := a.handleDynamicFallbackDelivery(
		promptCtx, req.SessionId, prompt, a.sessionModel(req.SessionId),
	); handled {
		return resp, err
	}
	// Dynamic unclassified fallback scenarios must return a terminal ACP
	// RequestError directly from Prompt, just like real provider failures.
	if resp, err, handled := a.handleDynamicUnclassifiedFallback(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	if resp, err, handled := a.handleMockInterruptionContinuation(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	if resp, err, handled := a.handleRetainedCapacity(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	// The real OpenCode agent identity returns the captured admission refusal
	// after advisory native retry metadata. KANDEV_MOCK_PROVIDERS selects this
	// identity, so the production OpenCode dialect and classifier both run.
	if resp, err, handled := a.handleOpenCodeCapacity(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	// The /overloaded scenario must surface a real prompt-time ACP *error*
	// (a JSON-RPC error response), which handlePrompt's emitter cannot do —
	// so intercept it here and return the error from Prompt directly.
	if resp, err, handled := a.handleOverloaded(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	// This synthetic terminal ACP error follows the same projection path as a
	// provider failure and exercises the Codex signature end to end.
	if resp, err, handled := a.handleCodexRateLimit(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	// Same rationale as /overloaded above: /transport-lost must also surface a
	// real prompt-time ACP error, so it is intercepted here rather than routed
	// through handlePrompt's emitter.
	if resp, err, handled := a.handleTransportLost(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	// Generic prompt-error continuity: a real error response on a live
	// connection, with no capacity marker or transient keyword.
	if resp, err, handled := a.handlePromptErrorContinuity(promptCtx, req.SessionId, prompt); handled {
		return resp, err
	}
	a.mu.Lock()
	sessionMCPServers := cloneMCPServerDefs(a.sessionMCPServers[req.SessionId])
	supportsCompaction := a.clientSupportsCompaction
	supportsOpenCodeChildUpdates := a.clientSupportsOpenCodeChildUpdates
	a.mu.Unlock()
	e := &emitter{
		ctx: promptCtx, conn: a.conn, sid: req.SessionId, mcpServers: sessionMCPServers,
		registerDetachedWork: a.registerDetachedWork, supportsCompaction: supportsCompaction,
		rawOut: a.rawOut, openCodeChildUpdates: supportsOpenCodeChildUpdates,
	}
	handlePrompt(e, prompt, a.sessionModel(req.SessionId))
	if promptCtx.Err() != nil {
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil
	}
	go a.emitPromptSuggestionAfterResponse(req.SessionId, prompt)
	response := acp.PromptResponse{StopReason: acp.StopReasonEndTurn, Usage: mockPromptUsage(prompt)}
	if isContentFilterFixturePrompt(stripKandevSystem(prompt)) {
		// Mock-only structured evidence: no production ACP wire field is
		// established, so the shared classifier consumes only this explicit
		// fixture marker.
		response.Meta = map[string]any{"kandevMock": map[string]any{"content_filtered": true}}
	}
	return response, nil
}

func (a *mockAgent) sessionModel(sessionID acp.SessionId) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, option := range a.sessionConfig[sessionID] {
		if option.Select != nil && option.Select.Id == modelConfigID && option.Select.CurrentValue != "" {
			return string(option.Select.CurrentValue)
		}
	}
	return a.model
}

func (a *mockAgent) handleConfigurationCommandFeedback(
	ctx context.Context,
	sessionID acp.SessionId,
	prompt string,
) (bool, error) {
	parts := strings.Fields(prompt)
	if len(parts) != 2 || parts[0] != "/model" || parts[1] != string(modelSmart) {
		return false, nil
	}
	timer := time.NewTimer(750 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return true, ctx.Err()
	case <-timer.C:
	}

	a.mu.Lock()
	previous, ok := a.sessionConfig[sessionID]
	if !ok {
		a.mu.Unlock()
		return false, nil
	}
	mode := mockConfigOptionValue(previous, "mode")
	options := mockSessionConfigOptionsForModel(string(modelSmart))
	for i := range options {
		if options[i].Select != nil && options[i].Select.Id == "mode" && mode != "" &&
			mockConfigOptionContainsValue(options[i].Select.Options, mode) {
			options[i].Select.CurrentValue = mode
		}
	}
	a.sessionConfig[sessionID] = cloneSessionConfigOptions(options)
	conn := a.conn
	a.mu.Unlock()

	if conn != nil {
		_ = conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: sessionID,
			Update: acp.SessionUpdate{
				ConfigOptionUpdate: &acp.SessionConfigOptionUpdate{ConfigOptions: cloneSessionConfigOptions(options)},
			},
		})
	}
	return true, nil
}

// Cancel handles session cancellation.
func (a *mockAgent) Cancel(_ context.Context, req acp.CancelNotification) error {
	a.mu.Lock()
	cancelHold := a.promptCancelHolds[req.SessionId]
	cancelPrompt := a.promptCancels[req.SessionId]
	a.mu.Unlock()
	a.cancelDetachedWork(req.SessionId)
	if cancelHold != nil {
		select {
		case <-cancelHold:
		default:
			close(cancelHold)
		}
		return nil
	}
	if cancelPrompt != nil {
		cancelPrompt()
	}
	return nil
}

// Authenticate handles auth requests (no-op for mock).
func (a *mockAgent) Authenticate(_ context.Context, _ acp.AuthenticateRequest) (acp.AuthenticateResponse, error) {
	return acp.AuthenticateResponse{}, nil
}

// SetSessionMode reports the accepted mode through the ACP update that real
// agents use. The host must observe this report before it claims convergence.
func (a *mockAgent) SetSessionMode(_ context.Context, req acp.SetSessionModeRequest) (acp.SetSessionModeResponse, error) {
	traceACP("set_mode", string(req.SessionId), map[string]string{"mode_id": string(req.ModeId)})
	modes := a.catalogModes(mockDefaultMode)
	if modes == nil || !slices.ContainsFunc(modes.AvailableModes, func(mode acp.SessionMode) bool { return mode.Id == req.ModeId }) {
		return acp.SetSessionModeResponse{}, fmt.Errorf("unknown mock mode %q", req.ModeId)
	}
	a.mu.Lock()
	if !a.sessions[req.SessionId] {
		a.mu.Unlock()
		return acp.SetSessionModeResponse{}, fmt.Errorf("unknown mock session %q", req.SessionId)
	}
	if a.sessionModes == nil {
		a.sessionModes = make(map[acp.SessionId]acp.SessionModeId)
	}
	a.sessionModes[req.SessionId] = req.ModeId
	a.mu.Unlock()
	go a.emitCurrentModeAfterDelay(req.SessionId, req.ModeId)
	return acp.SetSessionModeResponse{}, nil
}

// emitCurrentModeAfterDelay defers the report so the JSON-RPC response for
// session/set_mode is written first. Real agents use that order: the reply
// acknowledges the request, the notification carries the mode that ended up in
// force.
func (a *mockAgent) emitCurrentModeAfterDelay(sid acp.SessionId, mode acp.SessionModeId) {
	time.Sleep(20 * time.Millisecond)
	a.mu.Lock()
	conn := a.conn
	a.mu.Unlock()
	if conn == nil {
		return
	}
	_ = conn.SessionUpdate(context.Background(), acp.SessionNotification{
		SessionId: sid,
		Update: acp.SessionUpdate{
			CurrentModeUpdate: &acp.SessionCurrentModeUpdate{CurrentModeId: mode},
		},
	})
}

func traceSetSessionConfigOption(value *acp.SetSessionConfigOptionValueId) {
	if value == nil {
		return
	}
	traceACP("set_config_option", string(value.SessionId), map[string]string{
		"config_id": string(value.ConfigId),
		"value":     string(value.Value),
	})
}

func (a *mockAgent) SetSessionConfigOption(ctx context.Context, req acp.SetSessionConfigOptionRequest) (acp.SetSessionConfigOptionResponse, error) {
	traceSetSessionConfigOption(req.ValueId)
	if req.ValueId == nil {
		return acp.SetSessionConfigOptionResponse{}, fmt.Errorf("mock agent supports select config options only")
	}
	if err := a.maybeEmitStartupModelWarning(ctx, req.ValueId); err != nil {
		return acp.SetSessionConfigOptionResponse{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	options, ok := a.sessionConfig[req.ValueId.SessionId]
	if !ok {
		return acp.SetSessionConfigOptionResponse{}, fmt.Errorf("unknown mock session %q", req.ValueId.SessionId)
	}
	options = cloneSessionConfigOptions(options)
	found := false
	for i := range options {
		if options[i].Select == nil || options[i].Select.Id != req.ValueId.ConfigId {
			continue
		}
		if !mockConfigOptionContainsValue(options[i].Select.Options, req.ValueId.Value) {
			return acp.SetSessionConfigOptionResponse{}, fmt.Errorf(
				"unknown value %q for mock config option %q", req.ValueId.Value, req.ValueId.ConfigId,
			)
		}
		options[i].Select.CurrentValue = req.ValueId.Value
		found = true
		break
	}
	if !found {
		return acp.SetSessionConfigOptionResponse{}, fmt.Errorf("unknown mock config option %q", req.ValueId.ConfigId)
	}
	if req.ValueId.ConfigId == modelConfigID {
		modeValue := mockConfigOptionValue(options, "mode")
		options = a.catalogConfigOptions(string(req.ValueId.Value))
		for i := range options {
			if options[i].Select != nil && options[i].Select.Id == "mode" && modeValue != "" {
				if mockConfigOptionContainsValue(options[i].Select.Options, modeValue) {
					options[i].Select.CurrentValue = modeValue
				}
			}
		}
	}
	a.sessionConfig[req.ValueId.SessionId] = options
	return acp.SetSessionConfigOptionResponse{ConfigOptions: cloneSessionConfigOptions(options)}, nil
}

func mockConfigOptionValue(options []acp.SessionConfigOption, id acp.SessionConfigId) acp.SessionConfigValueId {
	for _, option := range options {
		if option.Select != nil && option.Select.Id == id {
			return option.Select.CurrentValue
		}
	}
	return ""
}

func mockConfigOptionContainsValue(options acp.SessionConfigSelectOptions, value acp.SessionConfigValueId) bool {
	if options.Ungrouped != nil {
		for _, option := range *options.Ungrouped {
			if option.Value == value {
				return true
			}
		}
	}
	if options.Grouped != nil {
		for _, group := range *options.Grouped {
			for _, option := range group.Options {
				if option.Value == value {
					return true
				}
			}
		}
	}
	return false
}

// CloseSession releases any state for a session (no-op for mock).
func (a *mockAgent) CloseSession(_ context.Context, req acp.CloseSessionRequest) (acp.CloseSessionResponse, error) {
	a.mu.Lock()
	delete(a.sessions, req.SessionId)
	delete(a.sessionConfig, req.SessionId)
	delete(a.sessionModes, req.SessionId)
	delete(a.commandsEmitted, req.SessionId)
	dynamicFallbackCounterID := a.dynamicFallbackCounterSessions[req.SessionId]
	delete(a.dynamicFallbackCounterSessions, req.SessionId)
	a.mu.Unlock()
	if dynamicFallbackCounterID == "" {
		if raw, err := os.ReadFile(dynamicUnclassifiedFallbackBindingPath(req.SessionId)); err == nil {
			dynamicFallbackCounterID = acp.SessionId(strings.TrimSpace(string(raw)))
		}
	}
	_ = os.Remove(overloadedCounterPath(req.SessionId))
	_ = os.Remove(codexRateLimitCounterPath(req.SessionId))
	clearRetainedCapacityCounters(req.SessionId)
	_ = os.Remove(transportLostCounterPath(req.SessionId))
	_ = os.Remove(promptErrorCounterPath(req.SessionId))
	_ = os.Remove(mockContinuationPath(req.SessionId))
	if dynamicFallbackCounterID == "" {
		_ = os.Remove(dynamicUnclassifiedFallbackCounterPath(req.SessionId))
	}
	return acp.CloseSessionResponse{}, nil
}

// DeleteSession is not supported by the mock agent.
func (a *mockAgent) DeleteSession(
	_ context.Context,
	_ acp.DeleteSessionRequest,
) (acp.DeleteSessionResponse, error) {
	return acp.DeleteSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionDelete)
}

// ListSessions is not supported by the mock and returns an empty list.
func (a *mockAgent) ListSessions(_ context.Context, _ acp.ListSessionsRequest) (acp.ListSessionsResponse, error) {
	return acp.ListSessionsResponse{}, nil
}

func mockResumeCapability() *acp.SessionResumeCapabilities {
	if !mockAgentLoadSessionEnabled() || os.Getenv("E2E_MOCK_AGENT_LOAD_ONLY") == "true" {
		return nil
	}
	return &acp.SessionResumeCapabilities{}
}

// ResumeSession refreshes the endpoints of a live conversation without replay.
// A new process has no live conversation and needs the adapter's session/load fallback.
func (a *mockAgent) ResumeSession(_ context.Context, req acp.ResumeSessionRequest) (acp.ResumeSessionResponse, error) {
	a.recordPromptSuggestionRequest(req.SessionId, req.Meta)
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.sessions[req.SessionId] {
		return acp.ResumeSessionResponse{}, acp.NewMethodNotFound(acp.AgentMethodSessionResume)
	}
	a.sessionMCPServers[req.SessionId] = registerACPMcpServers(req.McpServers)
	mode := a.sessionModes[req.SessionId]
	if mode == "" {
		mode = mockDefaultMode
	}
	return acp.ResumeSessionResponse{
		ConfigOptions: cloneSessionConfigOptions(a.sessionConfig[req.SessionId]),
		Modes:         mockSessionModes(mode),
	}, nil
}

// emitAvailableCommandsOnce sends the available commands list once per session.
// Idempotent — guarded by `commandsEmitted` so callers (NewSession, LoadSession,
// first Prompt) can call it freely. Skips emission if the session was closed
// while the post-handshake delay was sleeping.
func (a *mockAgent) emitAvailableCommandsOnce(ctx context.Context, sid acp.SessionId) {
	a.mu.Lock()
	if !a.sessions[sid] {
		a.mu.Unlock()
		return
	}
	if a.commandsEmitted[sid] {
		a.mu.Unlock()
		return
	}
	a.commandsEmitted[sid] = true
	a.mu.Unlock()

	_ = a.conn.SessionUpdate(ctx, acp.SessionNotification{
		SessionId: sid,
		Update: acp.SessionUpdate{
			AvailableCommandsUpdate: &acp.SessionAvailableCommandsUpdate{
				AvailableCommands: mockAvailableCommands(),
			},
		},
	})
}

// emitAvailableCommandsAfterDelay defers the emit so the JSON-RPC response for
// session/new or session/load is written to stdout first. Real ACP agents
// (OpenCode, Claude) emit available_commands_update notifications immediately
// after these handshakes, so kandev clients can populate slash menus before
// the first prompt — eager-init for quick chat depends on this.
func (a *mockAgent) emitAvailableCommandsAfterDelay(sid acp.SessionId) {
	time.Sleep(50 * time.Millisecond)
	a.emitAvailableCommandsOnce(context.Background(), sid)
}

// mockAvailableCommands returns the slash commands supported by the mock agent.
func mockAvailableCommands() []acp.AvailableCommand {
	hint := func(h string) *acp.AvailableCommandInput {
		return &acp.AvailableCommandInput{Unstructured: &acp.UnstructuredCommandInput{Hint: h}}
	}
	return []acp.AvailableCommand{
		{Name: "slow", Description: "Run a slow response (default 5s)", Input: hint("duration (e.g. 10s)")},
		{Name: "background", Description: "Spawn a subagent and stay foreground-idle (default 8s)", Input: hint("duration (e.g. 8s)")},
		{Name: "detached-background", Description: "Launch work that outlives the foreground turn (default 8s)", Input: hint("duration (e.g. 8s)")},
		{Name: "parked-fixture", Description: "e2e-only: delayed shell-kind detached launch, for scripting the probe before settle", Input: hint("settleDelay (e.g. 3s)")},
		{Name: "async-subagent-lifecycle", Description: "Replay an async Agent lifecycle (default 20s)", Input: hint("duration (e.g. 20s)")},
		{Name: "async-subagent-teardown", Description: "Replay async Agent work with a missing completion"},
		{Name: "async-followup", Description: "Agent-started follow-up with a status-less tool update"},
		{Name: toolKeyError, Description: "Simulate an error"},
		{Name: "overloaded", Description: "Simulate a transient 529 Overloaded error (fails once, then recovers)"},
		{Name: "e2e:dynamic-fallback-delivery", Description: "E2E: fail mock-fast and succeed mock-smart for fallback delivery"},
		{Name: "transport-lost", Description: "Simulate an ACP transport disconnect (fails once, then recovers)"},
		{Name: "prompt-error", Description: "Simulate a generic prompt error on a usable connection (fails once, then recovers)"},
		{Name: "thinking", Description: "Emit thinking/reasoning blocks"},
		{Name: "crash", Description: "Simulate agent crash"},
		{Name: "all", Description: "Demonstrate all message types"},
		{Name: "todo", Description: "Emit a todo list"},
		{Name: "mermaid", Description: "Emit a mermaid diagram"},
		{Name: "subagent", Description: "Emit a subagent sequence"},
		{Name: "subtask", Description: "Create a subtask of the current task via MCP", Input: hint("subtask title (optional)")},
		{Name: "tool:read", Description: "Emit a read file tool call"},
		{Name: "tool:edit", Description: "Emit an edit file tool call"},
		{Name: "tool:exec", Description: "Emit a shell exec tool call"},
		{Name: "tool:search", Description: "Emit a search tool call"},
		{Name: "markdown", Description: "Render all markdown/text types"},
		{Name: "sleep", Description: "Sleep without output (default 10s)", Input: hint("seconds (e.g. 30)")},
		{Name: "ask-single", Description: "Ask a single clarification question"},
		{Name: "ask-multiple", Description: "Ask multiple clarification questions"},
	}
}

// extractPromptText concatenates text content blocks from the prompt.
func extractPromptText(blocks []acp.ContentBlock) string {
	var parts []string
	for _, b := range blocks {
		if b.Text != nil {
			parts = append(parts, b.Text.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// --- Flag parsing (unchanged) ---

// parseModelFlag extracts --model value from command line args.
func parseModelFlag() string {
	return parseModelFromArgs(os.Args)
}

// parseModelFromArgs extracts --model value from the given args slice.
func parseModelFromArgs(args []string) string {
	for i, arg := range args[1:] {
		if arg == "--model" && i+1 < len(args)-1 {
			return args[i+2]
		}
		if v, ok := strings.CutPrefix(arg, "--model="); ok {
			return v
		}
	}
	return "mock-default"
}

// parseResumeFlag extracts --resume value from command line args.
func parseResumeFlag() string {
	return parseResumeFromArgs(os.Args)
}

// parseResumeFromArgs extracts --resume value from the given args slice.
func parseResumeFromArgs(args []string) string {
	for i, arg := range args[1:] {
		if arg == "--resume" && i+1 < len(args)-1 {
			return args[i+2]
		}
		if v, ok := strings.CutPrefix(arg, "--resume="); ok {
			return v
		}
	}
	return ""
}

// parseContinueFlag checks if -c is present in the command line args.
// Used by TUI mode for generic "continue last session" resume.
func parseContinueFlag() bool {
	return slices.Contains(os.Args[1:], "-c")
}

// parseFailOnResumeFlag checks if --fail-on-resume is present in the
// command-line args. When set together with a resume flag (-c / --resume),
// the mock-agent emits a "No conversation found to continue" message and
// exits 1, matching the real Claude CLI's behaviour and exercising the
// lifecycle manager's resume-fallback path.
func parseFailOnResumeFlag() bool {
	return parseFailOnResumeFromArgs(os.Args)
}

// parseFailOnResumeFromArgs reports whether --fail-on-resume is in args.
func parseFailOnResumeFromArgs(args []string) bool {
	return slices.Contains(args[1:], "--fail-on-resume")
}

// parseResumeDelayFlag returns the positive duration from --delay-resume. This
// is a mock-agent-only readiness fixture used by E2E resume tests.
func parseResumeDelayFlag() time.Duration {
	if delay := parseResumeDelayFromArgs(os.Args); delay > 0 {
		return delay
	}
	return parseResumeDelayFromValue(os.Getenv("E2E_MOCK_AGENT_RESUME_DELAY"))
}

// parseInitializeDelay is an E2E-only gate for observing a new session while
// its ACP handshake is still in progress.
func parseInitializeDelay() time.Duration {
	return parseResumeDelayFromValue(os.Getenv("E2E_MOCK_AGENT_INITIALIZE_DELAY"))
}

func parseResumeDelayFromArgs(args []string) time.Duration {
	for i, arg := range args[1:] {
		var raw string
		if arg == "--delay-resume" && i+1 < len(args)-1 {
			raw = args[i+2]
		} else if value, ok := strings.CutPrefix(arg, "--delay-resume="); ok {
			raw = value
		}
		if raw == "" {
			continue
		}
		if delay := parseResumeDelayFromValue(raw); delay > 0 {
			return delay
		}
	}
	return 0
}

func parseResumeDelayFromValue(raw string) time.Duration {
	delay, err := time.ParseDuration(strings.TrimSpace(raw))
	if err == nil && delay > 0 {
		return delay
	}
	return 0
}

// mcpConfigPayload is the JSON structure for --mcp-config.
type mcpConfigPayload struct {
	MCPServers map[string]mcpServerDef `json:"mcpServers"`
}

// parseMCPConfigFlag extracts --mcp-config value from command line args
// and returns the parsed MCP server definitions.
func parseMCPConfigFlag() map[string]mcpServerDef {
	raw := parseMCPConfigFromArgs(os.Args)
	if raw == "" {
		return nil
	}
	var payload mcpConfigPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		_, _ = fmt.Fprintf(logOutput, "mock-agent: failed to parse --mcp-config: %v\n", err)
		return nil
	}
	return payload.MCPServers
}

// parseMCPConfigFromArgs extracts --mcp-config value from the given args slice.
func parseMCPConfigFromArgs(args []string) string {
	for i, arg := range args[1:] {
		if arg == "--mcp-config" && i+1 < len(args)-1 {
			return args[i+2]
		}
		if v, ok := strings.CutPrefix(arg, "--mcp-config="); ok {
			return v
		}
	}
	return ""
}

// cancelHoldAcceptanceMarker identifies the E2E-only fixture and its optional
// prompt-correlated provider acceptance marker.
func cancelHoldAcceptanceMarker(prompt string) (string, bool) {
	command, marker, hasMarker := strings.Cut(strings.TrimSpace(stripKandevSystem(prompt)), " ")
	if !strings.EqualFold(command, "/e2e:cancel-hold") {
		return "", false
	}
	if !hasMarker {
		return "", true
	}
	return strings.TrimSpace(marker), true
}

func mockCancelHoldDuration() time.Duration {
	if raw := strings.TrimSpace(os.Getenv("KANDEV_E2E_CANCEL_HOLD_DURATION")); raw != "" {
		if duration, err := time.ParseDuration(raw); err == nil && duration >= 0 {
			return duration
		}
	}
	return 8 * time.Second
}

func waitForCancelHoldRelease(release string) error {
	// ACP cancels the request context before acknowledgement. The fixture keeps
	// that boundary pending until explicit release, bounded by the browser test budget.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return waitForScriptFile(ctx, release)
}
