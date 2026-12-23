package acp

import "strings"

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
