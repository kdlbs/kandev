package acp

import (
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const antigravitySubagentToolName = "invoke_subagent"

func parseAntigravitySubagentFrame(toolName string, _ map[string]any, _ string, rawInput any) (subagentFrame, bool) {
	if toolName != antigravitySubagentToolName {
		return subagentFrame{}, false
	}
	input, _ := rawInput.(map[string]any)
	role, _ := input["Role"].(string)
	typeName, _ := input["TypeName"].(string)
	prompt, _ := input["Prompt"].(string)
	return subagentFrame{
		provider:     "antigravity",
		name:         role,
		description:  role,
		prompt:       prompt,
		subagentType: typeName,
		result: SubagentTaskResult{
			Status:  subagentAsyncLaunchedStatus,
			IsAsync: true,
		},
	}, true
}

func parseAntigravityMCPToolCall(_ map[string]any, rawInput any) (mcpToolCallFrame, bool) {
	input, _ := rawInput.(map[string]any)
	server, _ := input["ServerName"].(string)
	tool, _ := input["ToolName"].(string)
	arguments, _ := input["Arguments"].(map[string]any)
	if arguments == nil || !validAntigravityMCPSegment(server) || !validAntigravityMCPSegment(tool) {
		return mcpToolCallFrame{}, false
	}
	return mcpToolCallFrame{name: server + "/" + tool, arguments: arguments}, true
}

func validAntigravityMCPSegment(value string) bool {
	return value != "" && strings.TrimSpace(value) == value && !strings.Contains(value, "/")
}

// normalizeAntigravityPromptUsage treats Antigravity 1.6.4's inclusion of
// thought tokens inside outputTokens as a nested reasoning detail. Older
// disjoint fixtures whose total includes both output and thought stay
// unchanged.
func normalizeAntigravityPromptUsage(
	usage *streams.PromptUsage,
	_ map[string]any,
) *streams.PromptUsage {
	if usage == nil || usage.ThoughtTokens <= 0 || !usage.OutputTokensPresent ||
		usage.ThoughtTokens > usage.OutputTokens || usage.TotalTokens <= 0 {
		return usage
	}
	withoutThought := usage.InputTokens + usage.CachedReadTokens + usage.CachedWriteTokens + usage.OutputTokens
	withThought := withoutThought + usage.ThoughtTokens
	if usage.TotalTokens != withThought && (usage.TotalTokens == withoutThought || usage.TotalTokens == usage.InputTokens+usage.OutputTokens) {
		thought := usage.ThoughtTokens
		usage.ReasoningOutputTokens = &thought
		usage.ThoughtTokens = 0
	}
	return usage
}
