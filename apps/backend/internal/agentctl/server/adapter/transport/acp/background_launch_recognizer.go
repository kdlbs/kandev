package acp

import (
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter/transport/acp/backgroundlaunch"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

func init() {
	backgroundlaunch.Register(claudeBackgroundLaunchRecognizer{})
	backgroundlaunch.Register(mockBackgroundLaunchRecognizer{})
}

// claudeBackgroundLaunchRecognizer implements backgroundlaunch.Recognizer
// for Claude: a shell_exec tool call is a detached background launch when
// the agent reports Background=true (spec D7's one shipped recogniser,
// reproducing the condition stampBackgroundShellWork checked inline before
// this seam existed).
type claudeBackgroundLaunchRecognizer struct{}

func (claudeBackgroundLaunchRecognizer) AgentID() string { return claudeAgentID }

func (claudeBackgroundLaunchRecognizer) RecognizesDetachedLaunch(payload *streams.NormalizedPayload) bool {
	return payload != nil && payload.ShellExec() != nil && payload.ShellExec().Background
}

// mockBackgroundLaunchRecognizer gives the controlled mock agent the same
// detached-shell shape it simulates for Claude. E2E fixtures use it for work
// that must outlive the foreground prompt.
type mockBackgroundLaunchRecognizer struct{}

func (mockBackgroundLaunchRecognizer) AgentID() string { return mockAgentID }

func (mockBackgroundLaunchRecognizer) RecognizesDetachedLaunch(payload *streams.NormalizedPayload) bool {
	return payload != nil && payload.ShellExec() != nil && payload.ShellExec().Background
}
