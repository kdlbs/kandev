package streams

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

const RichOutputTool = "kandev-rich-output/show_rich_output_kandev"

// RichOutput is attached by the local MCP handler, never by an adapter.
type RichOutput struct {
	Input  map[string]any `json:"input"`
	Result any            `json:"result"`
}

func (r *RichOutput) Metadata(id string) (map[string]any, error) {
	raw, err := json.Marshal(r)
	if err != nil || len(raw) > 1024*1024 || id == "" || fmt.Sprint(r.Input["version"]) != "2" || fmt.Sprint(r.Input["catalog_version"]) != "1" || r.Input["spec"] == nil {
		return nil, fmt.Errorf("invalid rich output publication")
	}
	payload := NewMCPTool(RichOutputTool, r.Input)
	payload.SetToolName(RichOutputTool)
	payload.Generic().Output = r.Result
	return map[string]any{"tool_name": RichOutputTool, "tool_call_id": id, "tool_title": "Rich output", "status": "complete", "normalized": payload, "rich_output_digest": fmt.Sprintf("%x", sha256.Sum256(raw))}, nil
}
