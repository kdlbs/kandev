package acpv2

import (
	"encoding/json"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func cloneV2ShellOutput(output *streams.ShellExecOutput) *streams.ShellExecOutput {
	if output == nil {
		return nil
	}
	clone := *output
	if output.ExitCode != nil {
		code := *output.ExitCode
		clone.ExitCode = &code
	}
	return &clone
}

func wireToolMetaMap(meta acp.Optional[json.RawMessage]) map[string]any {
	raw, ok := meta.Get()
	if !ok || len(raw) == 0 {
		return nil
	}
	var values map[string]any
	if json.Unmarshal(raw, &values) != nil {
		return nil
	}
	return values
}

const (
	contentTypeText = "text"
)

func shellOutputEligibleV2(
	patch wire.ToolCallUpdate, content []wire.ToolCallContent, event *streams.AgentEvent,
) bool {
	if !shellOutputEventEligible(event) || !shellOutputContentsV2(content) {
		return false
	}
	shell := event.NormalizedPayload.ShellExec()
	meta := wireToolMetaMap(patch.Meta)
	if event.ToolStatus == toolStatusRunning && shell.Output.ExitCode == nil {
		return shellOutputProgressPatch(patch) && shellOutputMetadataV2(meta, event.ToolCallID)
	}
	return shellTerminalToolStatus(event.ToolStatus) &&
		shellCompactTerminalMetadataV2(meta, event.ToolCallID)
}

func shellOutputEventEligible(event *streams.AgentEvent) bool {
	if event == nil || event.Type != streams.EventTypeToolUpdate ||
		event.NormalizedPayload == nil || event.NormalizedPayload.BackgroundWork() != nil {
		return false
	}
	shell := event.NormalizedPayload.ShellExec()
	return shell != nil && !shell.Background && shell.Output != nil
}

func shellOutputProgressPatch(patch wire.ToolCallUpdate) bool {
	return !patch.Title.IsSet() && !patch.Name.IsSet() && !patch.Kind.IsSet() &&
		!patch.RawInput.IsSet() && !patch.RawOutput.IsSet() && !patch.Locations.IsSet()
}

func shellTerminalToolStatus(status string) bool {
	switch status {
	case toolStatusCompleted, toolStatusError, toolStatusCancelled:
		return true
	default:
		return false
	}
}

func shellOutputContentsV2(content []wire.ToolCallContent) bool {
	for _, item := range content {
		if item.Content == nil || !shellOutputContentBlock(item.Content) {
			return false
		}
	}
	return true
}

func shellOutputContentBlock(block *wire.ContentBlock) bool {
	if block == nil || block.Type != contentTypeText {
		return false
	}
	projected := *projectedContent(block)
	projected.Text = ""
	return projected == (streams.ContentBlock{Type: contentTypeText})
}

func shellOutputMetadataV2(meta map[string]any, toolID string) bool {
	for key, value := range meta {
		if key != "terminal_output" && key != "terminal_output_delta" {
			return false
		}
		if fields, ok := value.(map[string]any); ok {
			for field, fieldValue := range fields {
				switch field {
				case "data":
				case "terminal_id":
					terminalID, ok := fieldValue.(string)
					if !ok || terminalID != toolID {
						return false
					}
				default:
					return false
				}
			}
		}
		if _, ok := terminalOutputDataV2(value); !ok {
			return false
		}
	}
	return true
}

func terminalOutputDataV2(value any) (string, bool) {
	if data, ok := value.(string); ok {
		return data, true
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return "", false
	}
	data, ok := fields["data"].(string)
	return data, ok
}

func shellCompactTerminalMetadataV2(meta map[string]any, toolID string) bool {
	output := make(map[string]any, len(meta))
	for key, value := range meta {
		if key == "terminal_exit" {
			fields, ok := value.(map[string]any)
			if !ok {
				return false
			}
			for field := range fields {
				if field != "exit_code" && field != "code" {
					return false
				}
			}
			continue
		}
		output[key] = value
	}
	return shellOutputMetadataV2(output, toolID)
}
