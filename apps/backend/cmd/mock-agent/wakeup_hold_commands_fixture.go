package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

const (
	wakeupHoldCommandsFixtureLimit = 2 * time.Minute
	wakeupHoldReportedCommand      = "sleep 31"
	wakeupHoldUnreportedCommand    = "sleep 32"
)

func scenarioWakeupHoldCommands(e *emitter) {
	e.text("Background shell is waiting to finish.")
	signalFile := strings.TrimSpace(os.Getenv(mockWakeupHoldSignalEnv))
	if signalFile == "" {
		e.text("The process-group fixture is not configured.")
		return
	}

	background := &emitter{ctx: context.Background(), conn: e.conn, sid: e.sid}
	reportedID := acp.ToolCallId("wakeup-hold-reported-shell")
	background.startDetachedBackgroundShell(
		reportedID,
		wakeupHoldReportedCommand,
		"Reported follow-up shell",
	)
	background.completeDetachedBackgroundShell(reportedID, "Command running in background.")

	reported, err := startWakeupHoldCommand(wakeupHoldReportedCommand)
	if err != nil {
		_, _ = fmt.Fprintf(logOutput, "mock-agent: failed to start reported hold command: %v\n", err)
		writeWakeupHoldFixtureMarker(signalFile+".ready", "ready")
		writeWakeupHoldFixtureMarker(signalFile+".done", "done")
		return
	}
	unreported, err := startWakeupHoldCommand(wakeupHoldUnreportedCommand)
	if err != nil {
		stopWakeupHoldCommand(reported)
		_, _ = fmt.Fprintf(logOutput, "mock-agent: failed to start unreported hold command: %v\n", err)
		writeWakeupHoldFixtureMarker(signalFile+".ready", "ready")
		writeWakeupHoldFixtureMarker(signalFile+".done", "done")
		return
	}
	writeWakeupHoldFixtureMarker(signalFile+".ready", "ready")

	go waitWakeupHoldCommandsFixture(signalFile, reported, unreported)
	waitClaudeTerminalFixture(e.ctx, wakeupHoldCommandsFixtureLimit)
	writeWakeupHoldFixtureMarker(signalFile+".prompt-done", "done")
}

func waitWakeupHoldCommandsFixture(signalFile string, commands ...*exec.Cmd) {
	ctx, cancel := context.WithTimeout(context.Background(), wakeupHoldCommandsFixtureLimit)
	defer cancel()
	waitClaudeTerminalSignal(ctx, signalFile, "cancel")
	for _, command := range commands {
		stopWakeupHoldCommand(command)
	}
	writeWakeupHoldFixtureMarker(signalFile+".done", "done")
}
