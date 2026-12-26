package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	agentctltypes "github.com/kandev/kandev/internal/agentctl/types"
)

const (
	agentctlCommandPollInterval = 100 * time.Millisecond
	agentctlCommandIdleSeconds  = 60
	// agentctlCommandOutputLimit bounds what one setup step keeps. The full
	// output is still returned to the caller for diagnostics.
	agentctlCommandOutputLimit = 32 * 1024
)

// errAgentctlCommandTimedOut marks a command that hit its own timeout rather
// than a caller cancellation.
var errAgentctlCommandTimedOut = errors.New("agentctl command timed out")

// agentctlCommandRequest runs one shell command through agentctl.
//
// agentctl forgets a process once it exits, so the shared command form prints
// an exit marker and sleeps long enough for the last output to be read before
// the caller stops the owned process. Environment values travel in the process
// environment, never in command text.
type agentctlCommandRequest struct {
	Client    agentctlCommandClient
	SessionID string
	Command   string
	WorkDir   string
	Env       map[string]string
	Timeout   time.Duration
	OnOutput  func(current string)
}

func (r agentctlCommandRequest) validate() error {
	if r.Client == nil {
		return errors.New("agentctl command client is required")
	}
	if strings.TrimSpace(r.Command) == "" {
		return errors.New("agentctl command is required")
	}
	return nil
}

func startAgentctlCommand(ctx context.Context, req agentctlCommandRequest) (*agentctl.ProcessInfo, error) {
	process, err := req.Client.StartProcess(ctx, agentctl.StartProcessRequest{
		SessionID: req.SessionID,
		Kind:      agentctltypes.ProcessKindCustom,
		Command: "(\n" + req.Command + "\n); printf '\\n" + agentctlExitMarker + "%s\\n' \"$?\"; exec sleep " +
			fmt.Sprintf("%d", agentctlCommandIdleSeconds),
		WorkingDir: req.WorkDir,
		Env:        req.Env,
	})
	if err != nil {
		return nil, err
	}
	if process == nil || process.ID == "" {
		return nil, errors.New("agentctl command returned no process")
	}
	return process, nil
}

func runAgentctlCommand(ctx context.Context, req agentctlCommandRequest) ([]byte, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}
	runCtx := ctx
	cancel := func() {}
	if req.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, req.Timeout)
	}
	defer cancel()

	process, err := startAgentctlCommand(runCtx, req)
	if err != nil {
		return nil, err
	}
	processID := process.ID
	// The owned process must never outlive the command, including timeout,
	// cancellation and error paths.
	defer func() {
		_ = req.Client.StopProcess(context.WithoutCancel(ctx), processID)
	}()

	lastStreamed := ""
	for {
		if output, exitCode, done := agentctlCommandResult(process); done {
			if exitCode != 0 {
				return output, &agentctlProcessError{status: agentctltypes.ProcessStatusExited, exitCode: &exitCode}
			}
			return output, nil
		}
		if req.OnOutput != nil {
			current := agentctlCommandStreamingText(process)
			if current != lastStreamed {
				lastStreamed = current
				req.OnOutput(current)
			}
		}
		if runCtx.Err() != nil {
			return []byte(agentctlCommandStreamingText(process)), agentctlCommandStopError(ctx, runCtx)
		}
		select {
		case <-runCtx.Done():
		case <-time.After(agentctlCommandPollInterval):
		}
		if runCtx.Err() != nil {
			continue
		}
		next, err := req.Client.GetProcess(runCtx, processID, true)
		if err != nil {
			// A transport-level cancellation is reported as the command's
			// cancellation; other failures remain real command failures.
			if runCtx.Err() != nil {
				continue
			}
			return nil, err
		}
		process = next
	}
}

// agentctlCommandStopError separates the command's own timeout from a caller
// cancellation.
func agentctlCommandStopError(ctx, runCtx context.Context) error {
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return errAgentctlCommandTimedOut
	}
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return runCtx.Err()
}

func agentctlCommandStreamingText(process *agentctl.ProcessInfo) string {
	if process == nil {
		return ""
	}
	var builder strings.Builder
	for _, chunk := range process.Output {
		builder.WriteString(chunk.Data)
	}
	text := builder.String()
	if index := strings.LastIndex(text, agentctlExitMarker); index >= 0 {
		text = strings.TrimSuffix(text[:index], "\n")
	}
	return text
}

func boundedAgentctlOutput(text string) string {
	if len(text) <= agentctlCommandOutputLimit {
		return text
	}
	return text[len(text)-agentctlCommandOutputLimit:]
}
