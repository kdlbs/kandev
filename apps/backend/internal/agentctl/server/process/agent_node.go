package process

import (
	"os"
	"runtime"

	"github.com/kandev/kandev/internal/common/agentlaunch"
)

// isolateAgentNode routes an npx agent command through this binary's launcher
// when the instance asks for a Node.js chosen outside the workspace.
func (m *Manager) isolateAgentNode(args []string) []string {
	if !m.cfg.IsolateAgentNode || runtime.GOOS == checkpointWindowsOS {
		return args
	}
	executable, err := os.Executable()
	if err != nil {
		m.logger.Warn("agent launcher is unavailable")
		return args
	}
	return agentlaunch.Wrap(executable, args)
}

func (o *PassthroughOwner) isolatedRequest(req InteractiveStartRequest) InteractiveStartRequest {
	req.Command = o.manager.isolateAgentNode(req.Command)
	return req
}
