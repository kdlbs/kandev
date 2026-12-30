package acp

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type copilotShellPhase uint8

const (
	copilotShellRunning copilotShellPhase = iota
	copilotShellExited
	copilotShellStopped
)

// Copilot reports a shell's state only in the final line of its result text.
var (
	copilotShellWaitingLine = regexp.MustCompile(`^<command with shellId: (.+) is still running after \d+ seconds\. .*>$`)
	copilotShellStartedLine = regexp.MustCompile(`^<command started in background with shellId: (.+)>$`)
	copilotShellExitedLine  = regexp.MustCompile(`^<shellId: (.+) completed with exit code (-?\d+)>$`)
	copilotShellStoppedLine = regexp.MustCompile(`^<command with id: (.+) stopped>$`)
)

type copilotShellResult struct {
	shellID  string
	phase    copilotShellPhase
	exitCode *int
}

// copilotShellLaunch retains the launch call after its tool result completes.
type copilotShellLaunch struct {
	toolCallID       string
	parentToolCallID string
	payload          *streams.NormalizedPayload
}

type copilotShellKey struct {
	sessionID string
	shellID   string
}

// parseCopilotShellResult accepts a status only when the structured shell ID
// and the complete final line name the same shell. Command output precedes that
// line, so it cannot supply the status.
func parseCopilotShellResult(rawOutput any) (copilotShellResult, bool) {
	output, _ := rawOutput.(map[string]any)
	structured, _ := output["structuredContent"].(map[string]any)
	shellID, _ := structured["shellId"].(string)
	content, _ := output["content"].(string)
	if shellID == "" || content == "" {
		return copilotShellResult{}, false
	}
	line := content[strings.LastIndexByte(content, '\n')+1:]
	result := copilotShellResult{shellID: shellID}
	var match []string
	if match = copilotShellWaitingLine.FindStringSubmatch(line); match != nil {
		result.phase = copilotShellRunning
	} else if match = copilotShellStartedLine.FindStringSubmatch(line); match != nil {
		result.phase = copilotShellRunning
	} else if match = copilotShellStoppedLine.FindStringSubmatch(line); match != nil {
		result.phase = copilotShellStopped
	} else if match = copilotShellExitedLine.FindStringSubmatch(line); match != nil {
		exitCode, err := strconv.Atoi(match[2])
		if err != nil {
			return copilotShellResult{}, false
		}
		result.phase = copilotShellExited
		result.exitCode = &exitCode
	}
	if match == nil || match[1] != shellID {
		return copilotShellResult{}, false
	}
	return result, true
}

// trackCopilotShellLocked records a launch that is still running, or returns
// the settlement event for a tracked launch that ended. launched reports that
// the current call started the shell. Replayed and historical results are not
// liveness evidence.
func (a *Adapter) trackCopilotShellLocked(
	sessionID, toolCallID, parentToolCallID string,
	payload *streams.NormalizedPayload,
	rawOutput any,
	historical bool,
) (settlement *AgentEvent, launched bool) {
	if a.agentID != copilotAgentID || !a.backgroundWorkEnabled || a.isLoadingSession {
		return nil, false
	}
	result, ok := parseCopilotShellResult(rawOutput)
	if !ok {
		return nil, false
	}
	key := copilotShellKey{sessionID: sessionID, shellID: result.shellID}
	if result.phase != copilotShellRunning {
		launch, tracked := a.copilotShells[key]
		if !tracked {
			return nil, false
		}
		delete(a.copilotShells, key)
		settlement := launch.settle(sessionID, result)
		if result.phase == copilotShellExited {
			// The shell can have exited long before this result was read.
			settlement.BackgroundWork.FinishedAt = nil
		}
		return settlement, false
	}
	if historical || payload == nil || payload.ShellExec() == nil || payload.ShellExec().Command == "" {
		return nil, false
	}
	payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, toolCallID, true, false)
	payload.SetBackgroundWorkCapabilities(streams.InspectionOnlyWorkloadCapabilities())
	if a.copilotShells == nil {
		a.copilotShells = make(map[copilotShellKey]copilotShellLaunch)
	}
	a.copilotShells[key] = copilotShellLaunch{
		toolCallID:       toolCallID,
		parentToolCallID: parentToolCallID,
		payload:          payload.Snapshot(),
	}
	return nil, true
}

func (l copilotShellLaunch) settle(sessionID string, result copilotShellResult) *AgentEvent {
	l.payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, l.toolCallID, true, true)
	observation := detachedShellEndObservation(l.payload, l.toolCallID, time.Now().UTC())
	observation.ExitCode = result.exitCode
	if result.exitCode != nil {
		ensureShellOutput(l.payload.ShellExec()).ExitCode = result.exitCode
	}
	status := toolStatusComplete
	switch {
	case result.phase == copilotShellStopped:
		observation.State = streams.RunStateInterrupted
	case result.exitCode != nil && *result.exitCode != 0:
		observation.State = streams.RunStateFailed
		status = toolStatusError
	default:
		observation.State = streams.RunStateCompleted
	}
	return &AgentEvent{
		Type:              streams.EventTypeToolUpdate,
		SessionID:         sessionID,
		ToolCallID:        l.toolCallID,
		ParentToolCallID:  l.parentToolCallID,
		ToolStatus:        status,
		NormalizedPayload: l.payload,
		BackgroundWork:    observation,
	}
}
