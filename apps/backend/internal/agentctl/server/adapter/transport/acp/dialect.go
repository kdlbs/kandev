package acp

import (
	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"time"
)

const stopReasonEndTurn = "end_turn"

const (
	acpSessionUpdateToolCall       = "tool_call"
	acpSessionUpdateToolCallUpdate = "tool_call_update"
	acpToolCallKindOther           = "other"
)

// acpDialect contains pure compatibility decisions for an agent's observed
// ACP implementation. The Adapter remains responsible for RPC execution,
// session state, serialization, and event delivery.
type acpDialect struct {
	goalBridge                  string
	nativeRetry                 func(AgentEvent, time.Time) nativeRetryObservation
	promptErrorKind             func(error) string
	continuationSupport         streams.ContinuationSupport
	continuationSupportForError func(error) streams.ContinuationSupport
	capacityContinuationSupport streams.CapacityContinuationSupport
	continuationError           func(error) bool
	normalizeSessionConfig      func(
		[]streams.ConfigOption,
		[]modelInfo,
		string,
	) []streams.ConfigOption
	configAfterModelChange func(
		[]streams.ConfigOption,
		[]modelInfo,
		string,
	) ([]streams.ConfigOption, []string)
	modelChangeRequest   func(dialectConfigChange) (*dialectRPC, error)
	configChangeRequest  func(dialectConfigChange) (*dialectRPC, error)
	suppressNotification func(acp.SessionNotification) bool
	contextWindow        func(map[string]any, []modelInfo, []streams.ConfigOption) (contextWindowSample, bool)
	normalizePromptUsage func(*streams.PromptUsage, map[string]any) *streams.PromptUsage
	subagentFrame        func(map[string]any, string, any) (subagentFrame, bool)
	subagentNamedFrame   func(string, map[string]any, string, any) (subagentFrame, bool)
	mcpWrapperName       string
	mcpToolCall          func(map[string]any, any) (mcpToolCallFrame, bool)
	cursorShellWatch     func(acp.SessionUpdate) (cursorShellWatchFrame, bool)
	mcpToolResult        func(any) (any, bool)
	responseAttemptReset func(map[string]any) bool
	permissionToolName   func(*string, map[string]any, string, string) *string
	subagentControl      func(string, map[string]any, any) streams.SubagentControl
	subagentResult       func(any) (SubagentTaskResult, bool)
	configurationCommand func(string, []modelInfo, []streams.ConfigOption, []streams.AvailableCommand) *configurationCommandSpec
	noticeStartupModel   func(acp.SessionUpdateNotice) (streams.SessionNoticeStartupModel, bool)
	replyDisposition     func(string, map[string]any) streams.ReplyDisposition
}

type mcpToolCallFrame struct {
	name      string
	arguments map[string]any
}

type dialectConfigChange struct {
	sessionID string
	configID  string
	value     string
	models    []modelInfo
	config    []streams.ConfigOption
}

type dialectRPC struct {
	// advertisedID names an advertised option to apply with
	// session/set_config_option. request is then sent only when the agent lacks
	// that method; an empty request.ModelId means there is no legacy form.
	advertisedID string
	request      acp.UnstableSetSessionModelRequest
	formatError  func(error) error
}

type contextWindowSample struct {
	used int64
	size int64
}

func newACPDialect(agentID string) acpDialect {
	switch agentID {
	case acpcompat.AntigravityAgentID:
		return acpDialect{
			configurationCommand: modelConfigurationCommand,
			subagentNamedFrame:   parseAntigravitySubagentFrame,
			mcpWrapperName:       "call_mcp_tool",
			mcpToolCall:          parseAntigravityMCPToolCall,
			normalizePromptUsage: normalizeAntigravityPromptUsage,
		}
	case grokAgentID:
		return newGrokACPDialect()
	case codexAgentID:
		return newCodexACPDialect()
	case cursorAgentID:
		return newCursorACPDialect()
	case claudeAgentID:
		return newClaudeACPDialect()
	case copilotAgentID:
		return newCopilotACPDialect()
	case openCodeAgentID:
		return newOpenCodeACPDialect()
	case mockAgentID:
		return newMockACPDialect()
	}
	return acpDialect{configurationCommand: modelConfigurationCommand}
}

func (d acpDialect) parseSubagentFrame(meta map[string]any, title string, rawInput any) (subagentFrame, bool) {
	if d.subagentFrame == nil {
		return subagentFrame{}, false
	}
	return d.subagentFrame(meta, title, rawInput)
}

func (d acpDialect) parseSubagentFrameWithName(
	toolName string,
	meta map[string]any,
	title string,
	rawInput any,
) (subagentFrame, bool) {
	if d.subagentNamedFrame != nil {
		return d.subagentNamedFrame(toolName, meta, title, rawInput)
	}
	return d.parseSubagentFrame(meta, title, rawInput)
}

func (d acpDialect) parseMCPToolCall(name *string, meta map[string]any, rawInput any) (mcpToolCallFrame, bool) {
	if d.mcpToolCall == nil || (d.mcpWrapperName != "" && (name == nil || *name != d.mcpWrapperName)) {
		return mcpToolCallFrame{}, false
	}
	return d.mcpToolCall(meta, rawInput)
}

func (d acpDialect) normalizeMCPToolResult(rawOutput any) (any, bool) {
	if d.mcpToolResult == nil {
		return nil, false
	}
	return d.mcpToolResult(rawOutput)
}

func (d acpDialect) sessionConfigOptions(
	meta map[string]any,
	options []acp.SessionConfigOption,
	models []modelInfo,
	currentModelID string,
) []streams.ConfigOption {
	base := convertACPConfigOptions(options)
	if len(base) == 0 {
		base = extractConfigOptions(meta)
	}
	if d.normalizeSessionConfig == nil {
		return base
	}
	return d.normalizeSessionConfig(base, models, currentModelID)
}

func (d acpDialect) modelConfigAfterChange(
	config []streams.ConfigOption,
	models []modelInfo,
	modelID string,
) ([]streams.ConfigOption, []string) {
	if d.configAfterModelChange == nil {
		return config, nil
	}
	return d.configAfterModelChange(config, models, modelID)
}

func (d acpDialect) modelRequest(change dialectConfigChange) (*dialectRPC, error) {
	if d.modelChangeRequest == nil {
		return nil, nil
	}
	return d.modelChangeRequest(change)
}

func (d acpDialect) configRequest(change dialectConfigChange) (*dialectRPC, error) {
	if d.configChangeRequest == nil {
		return nil, nil
	}
	return d.configChangeRequest(change)
}

func (d acpDialect) suppresses(notification acp.SessionNotification) bool {
	return d.suppressNotification != nil && d.suppressNotification(notification)
}

func (d acpDialect) contextSample(
	meta map[string]any,
	models []modelInfo,
	config []streams.ConfigOption,
) (contextWindowSample, bool) {
	if d.contextWindow == nil {
		return contextWindowSample{}, false
	}
	return d.contextWindow(meta, models, config)
}

func (d acpDialect) promptUsage(
	usage *streams.PromptUsage,
	meta map[string]any,
) *streams.PromptUsage {
	if d.normalizePromptUsage == nil {
		return usage
	}
	return d.normalizePromptUsage(usage, meta)
}

func (d acpDialect) resetsResponseAttempt(meta map[string]any) bool {
	return d.responseAttemptReset != nil && d.responseAttemptReset(meta)
}

func (d acpDialect) normalizePermissionToolName(
	name *string,
	meta map[string]any,
	title string,
	actionType string,
) *string {
	if d.permissionToolName == nil {
		return name
	}
	return d.permissionToolName(name, meta, title, actionType)
}

func (d acpDialect) parseSubagentControl(
	toolName string,
	meta map[string]any,
	rawInput any,
) streams.SubagentControl {
	if d.subagentControl == nil {
		return ""
	}
	return d.subagentControl(toolName, meta, rawInput)
}

func (d acpDialect) parseSubagentResult(rawOutput any) (SubagentTaskResult, bool) {
	if d.subagentResult == nil {
		return SubagentTaskResult{}, false
	}
	return d.subagentResult(rawOutput)
}

// noticeStartupModelEvidence returns provider evidence for a notice that is a
// startup model warning in this dialect. Unknown dialects keep ordinary notice
// delivery.
func (d acpDialect) noticeStartupModelEvidence(notice acp.SessionUpdateNotice) (streams.SessionNoticeStartupModel, bool) {
	if d.noticeStartupModel == nil {
		return streams.SessionNoticeStartupModel{}, false
	}
	return d.noticeStartupModel(notice)
}

// replyDispositionFor normalizes a prompt response's terminal status. Only a
// clean end_turn establishes an ordinary successful reply; cancellation,
// refusal, limits and unknown reasons are excluded. A dialect may add verified
// structured filter evidence, and invalid evidence fails closed.
func (d acpDialect) replyDispositionFor(
	stopReason string,
	meta map[string]any,
) streams.ReplyDisposition {
	if d.replyDisposition != nil {
		disposition := d.replyDisposition(stopReason, meta)
		if disposition.Valid() {
			if disposition != "" {
				return disposition
			}
		} else {
			return streams.ReplyDispositionExcluded
		}
	}
	if stopReason == string(acp.StopReasonEndTurn) {
		return streams.ReplyDispositionCompleted
	}
	return streams.ReplyDispositionExcluded
}
