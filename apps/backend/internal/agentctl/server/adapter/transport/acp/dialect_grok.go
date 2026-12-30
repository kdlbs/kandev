package acp

import (
	"errors"
	"fmt"
	"strings"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	grokAgentID                      = acpcompat.GrokAgentID
	grokReasoningEffortMetaKey       = acpcompat.GrokReasoningEffortMetaKey
	configOptionIDReasoningEffort    = acpcompat.GrokReasoningEffortOptionID
	configOptionCategoryThoughtLevel = "thought_level"
)

const (
	grokSubagentToolName            = "spawn_subagent"
	grokSubagentCompletedOutputType = "SubagentCompleted"
)

func newGrokACPDialect() acpDialect {
	return acpDialect{
		normalizeSessionConfig: grokNormalizeSessionConfig,
		configAfterModelChange: grokConfigAfterModelChange,
		modelChangeRequest:     grokModelChangeRequest,
		configChangeRequest:    grokConfigChangeRequest,
		suppressNotification: func(notification acp.SessionNotification) bool {
			return notification.Update.UserMessageChunk != nil
		},
		contextWindow:        grokContextWindow,
		normalizePromptUsage: normalizeGrokPromptUsage,
		subagentFrame:        parseGrokSubagentFrame,
		subagentResult:       parseGrokSubagentResult,
		mcpToolCall:          parseCursorMCPToolCall,
	}
}

func grokMetaToolName(meta map[string]any) string {
	if meta == nil {
		return ""
	}
	switch tool := meta["x.ai/tool"].(type) {
	case map[string]any:
		name, _ := tool["name"].(string)
		return name
	case map[string]string:
		return tool["name"]
	default:
		return ""
	}
}

func parseGrokSubagentFrame(meta map[string]any, _ string, rawInput any) (subagentFrame, bool) {
	if grokMetaToolName(meta) != grokSubagentToolName {
		return subagentFrame{}, false
	}
	input, _ := rawInput.(map[string]any)
	description, _ := input["description"].(string)
	prompt, _ := input["prompt"].(string)
	subagentType, _ := input["subagent_type"].(string)
	return subagentFrame{
		provider:     grokSubagentProvider,
		description:  description,
		prompt:       prompt,
		subagentType: subagentType,
	}, true
}

// parseGrokSubagentResult distinguishes a real foreground outcome from a
// detached launch. Only SubagentCompleted is an outcome; every other non-nil
// completion result leaves the child running in the background.
func parseGrokSubagentResult(rawOutput any) (SubagentTaskResult, bool) {
	out, ok := rawOutput.(map[string]any)
	if !ok {
		return SubagentTaskResult{}, false
	}
	outputType, _ := out["type"].(string)
	if outputType != grokSubagentCompletedOutputType {
		return SubagentTaskResult{IsAsync: true, Status: subagentAsyncLaunchedStatus}, true
	}
	output, _ := out["output"].(string)
	childID, _ := out["subagent_id"].(string)
	subagentType, _ := out["subagent_type"].(string)
	result := SubagentTaskResult{
		Status:         toolStatusCompleted,
		AgentID:        childID,
		ChildSessionID: childID,
		SubagentType:   subagentType,
		ResultText:     output,
	}
	if count, present := out["tool_calls"]; present {
		result.ToolUseCount = int(asInt64(count))
		result.ToolUseCountKnown = true
	}
	if duration, present := out["duration_ms"]; present {
		result.DurationMs = asInt64(duration)
	}
	return result, true
}

func grokNormalizeSessionConfig(
	base []streams.ConfigOption,
	models []modelInfo,
	currentModelID string,
) []streams.ConfigOption {
	return acpcompat.NormalizeSessionConfig(
		grokAgentID,
		base,
		toCompatModels(models),
		currentModelID,
	)
}

// grokSessionConfigOptions is retained as a focused parser entry point for
// captured-wire tests. Runtime selection goes through acpDialect.
func grokSessionConfigOptions(
	typed []streams.ConfigOption,
	meta map[string]any,
	models []modelInfo,
	currentModelID string,
) []streams.ConfigOption {
	base := typed
	if len(base) == 0 {
		base = extractConfigOptions(meta)
	}
	return grokNormalizeSessionConfig(base, models, currentModelID)
}

func grokConfigAfterModelChange(
	config []streams.ConfigOption,
	models []modelInfo,
	modelID string,
) ([]streams.ConfigOption, []string) {
	return acpcompat.ConfigAfterModelChange(grokAgentID, config, toCompatModels(models), modelID)
}

func grokModelChangeRequest(change dialectConfigChange) (*dialectRPC, error) {
	if len(change.models) > 0 && findModelInfo(change.models, change.value) == nil {
		return nil, fmt.Errorf("model %q is not in the agent's available models", change.value)
	}
	req := acp.UnstableSetSessionModelRequest{
		SessionId: acp.SessionId(change.sessionID),
		ModelId:   change.value,
	}
	if previous := currentGrokEffortFromConfig(change.config); previous != "" {
		if effort, err := acpcompat.ValidateGrokReasoningEffort(
			toCompatModels(change.models), change.value, previous,
		); err == nil {
			req.Meta = map[string]any{grokReasoningEffortMetaKey: effort}
		}
	}
	rpc := &dialectRPC{request: req, formatError: formatGrokSetModelError}
	if acpcompat.HasAdvertisedModelOption(change.config) {
		rpc.advertisedID = modelConfigOptionID(change.config)
	}
	return rpc, nil
}

func grokConfigChangeRequest(change dialectConfigChange) (*dialectRPC, error) {
	if isModelConfigID(change.configID, change.config) {
		return grokModelChangeRequest(change)
	}
	if change.configID != configOptionIDReasoningEffort {
		return nil, nil
	}
	if acpcompat.HasAdvertisedModelOption(change.config) {
		return grokAdvertisedEffortRequest(change), nil
	}
	modelID := currentModelFromConfig(change.config)
	effort, err := acpcompat.ValidateGrokReasoningEffort(
		toCompatModels(change.models), modelID, change.value,
	)
	if err != nil {
		return nil, err
	}
	return &dialectRPC{
		request:     grokEffortRequest(change.sessionID, modelID, effort),
		formatError: formatGrokReasoningError,
	}, nil
}

// grokAdvertisedEffortRequest returns nil when the session does not advertise
// reasoning effort, leaving the agent to reject the unknown option.
func grokAdvertisedEffortRequest(change dialectConfigChange) *dialectRPC {
	if currentGrokEffortFromConfig(change.config) == "" {
		return nil
	}
	rpc := &dialectRPC{advertisedID: change.configID, formatError: formatGrokReasoningError}
	modelID := currentModelFromConfig(change.config)
	effort, err := acpcompat.ValidateGrokReasoningEffort(
		toCompatModels(change.models), modelID, change.value,
	)
	if err == nil {
		rpc.request = grokEffortRequest(change.sessionID, modelID, effort)
	}
	return rpc
}

func grokEffortRequest(sessionID, modelID, effort string) acp.UnstableSetSessionModelRequest {
	return acp.UnstableSetSessionModelRequest{
		SessionId: acp.SessionId(sessionID),
		ModelId:   modelID,
		Meta:      map[string]any{grokReasoningEffortMetaKey: effort},
	}
}

func grokContextWindow(
	meta map[string]any,
	models []modelInfo,
	config []streams.ConfigOption,
) (contextWindowSample, bool) {
	sample, ok := acpcompat.GrokContextWindow(meta, toCompatModels(models), config)
	return contextWindowSample{used: sample.Used, size: sample.Size}, ok
}

// normalizeGrokPromptUsage converts Grok counts to the disjoint ledger columns.
// The reported total decides which counts input and output already contain.
// Without a matching total, cache belongs to input and reasoning to output.
func normalizeGrokPromptUsage(
	usage *streams.PromptUsage,
	meta map[string]any,
) *streams.PromptUsage {
	if usage == nil {
		return nil
	}
	reasoning := usage.ThoughtTokens
	if reasoning == 0 {
		reasoning = acpcompat.GrokReasoningTokens(meta)
	}
	cached := usage.CachedReadTokens + usage.CachedWriteTokens
	cacheInInput, reasoningInOutput := grokIncludedCounts(usage, cached, reasoning)
	if cacheInInput {
		usage.InputTokens -= cached
	}
	usage.ThoughtTokens = reasoning
	if reasoningInOutput {
		usage.ThoughtTokens = 0
		if reasoning > 0 {
			usage.ReasoningOutputTokens = &reasoning
		}
	}
	return usage
}

func grokIncludedCounts(usage *streams.PromptUsage, cached, reasoning int64) (cacheInInput, reasoningInOutput bool) {
	cacheFits := cached <= usage.InputTokens
	reasoningFits := usage.OutputTokensPresent && reasoning <= usage.OutputTokens
	base := usage.InputTokens + usage.OutputTokens
	switch usage.TotalTokens {
	case base:
		return cacheFits, reasoningFits
	case base + reasoning:
		return cacheFits, false
	case base + cached:
		return false, reasoningFits
	case base + cached + reasoning:
		return false, false
	default:
		return cacheFits, reasoningFits
	}
}

func toCompatModels(models []modelInfo) []acpcompat.Model {
	out := make([]acpcompat.Model, 0, len(models))
	for _, model := range models {
		out = append(out, acpcompat.Model{ID: model.ModelId, Name: model.Name, Meta: toStringMap(model.Meta)})
	}
	return out
}

func findModelInfo(models []modelInfo, modelID string) *modelInfo {
	for i := range models {
		if models[i].ModelId == modelID {
			return &models[i]
		}
	}
	return nil
}

func currentGrokEffortFromConfig(config []streams.ConfigOption) string {
	for _, option := range config {
		if option.ID == configOptionIDReasoningEffort {
			return option.CurrentValue
		}
	}
	return ""
}

func formatGrokReasoningError(err error) error {
	return fmt.Errorf("set grok reasoning effort failed: %w", err)
}

func formatGrokSetModelError(err error) error {
	if err == nil {
		return nil
	}
	var reqErr *acp.RequestError
	if errors.As(err, &reqErr) && reqErr.Message != "" {
		if isGrokIncompatibleAgentSwitchError(err) {
			message := reqErr.Message
			if !strings.Contains(message, "Start a new session") {
				message += ". Start a new session to use this model."
			}
			return fmt.Errorf("%s [MODEL_SWITCH_INCOMPATIBLE_AGENT]: %w", message, err)
		}
		return fmt.Errorf("set grok model failed: %s: %w", reqErr.Message, err)
	}
	return fmt.Errorf("set grok model failed: %w", err)
}

func isGrokIncompatibleAgentSwitchError(err error) bool {
	if err == nil {
		return false
	}
	var reqErr *acp.RequestError
	if errors.As(err, &reqErr) && grokErrorDataCode(reqErr.Data) == "MODEL_SWITCH_INCOMPATIBLE_AGENT" {
		return true
	}
	message := err.Error()
	return strings.Contains(message, "MODEL_SWITCH_INCOMPATIBLE_AGENT") ||
		(strings.Contains(message, "requires agent") && strings.Contains(message, "Start a new session"))
}

func grokErrorDataCode(data any) string {
	switch value := data.(type) {
	case map[string]any:
		code, _ := value["code"].(string)
		return code
	case map[string]string:
		return value["code"]
	default:
		return ""
	}
}
