package agents

import (
	"context"
	"errors"
	"os/exec"
)

// VerifyExecutorLaunch checks a bare provider command on the machine that is
// about to start it. Absolute paths come from a host-local runtime selection
// that was already verified, and any other command is a user override.
func VerifyExecutorLaunch(ctx context.Context, agentID, command string) error {
	var detect DetectOption
	var guidance string
	switch {
	case agentID == NewGrokACP().ID() && command == grokACPBin:
		detect = withGrokRuntime
		guidance = "grok on this executor is not a supported Grok CLI; install unified Grok: https://docs.grok.com/build/whats-new"
	case agentID == NewCursorACP().ID() && command == cursorACPBin:
		detect = withDistinctCursorRuntime
		guidance = "cursor-agent on this executor is not a separate Cursor CLI; install Cursor or use a Grok profile"
	default:
		return nil
	}
	// A missing executable keeps the process start error.
	if _, err := exec.LookPath(command); err != nil {
		return nil
	}
	found, _, err := detect(ctx)
	if err != nil {
		return err
	}
	if !found {
		return errors.New(guidance)
	}
	return nil
}
