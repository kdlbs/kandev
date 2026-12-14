package runtime

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

// LoadMCPAttachmentHistory decodes persisted MCP attachment metadata through
// the public runtime seam.
func LoadMCPAttachmentHistory(raw any) (streams.MCPAttachmentHistory, bool) {
	return lifecycle.LoadMCPAttachmentHistory(raw)
}
