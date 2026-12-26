package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

const (
	mockWakeupHoldSignalEnv = "E2E_MOCK_AGENT_WAKEUP_HOLD_SIGNAL_FILE"
	wakeupHoldFixtureLimit  = 2 * time.Minute
)

func scenarioWakeupHold(e *emitter) {
	e.text("Background shell is waiting to finish.")

	signalFile := strings.TrimSpace(os.Getenv(mockWakeupHoldSignalEnv))
	if signalFile == "" {
		waitClaudeTerminalFixture(e.ctx, wakeupHoldFixtureLimit)
		return
	}
	startWakeupHoldFixtureWorker(e, signalFile)
	waitClaudeTerminalFixture(e.ctx, wakeupHoldFixtureLimit)
	writeWakeupHoldFixtureMarker(signalFile+".prompt-done", "done")
}

func startWakeupHoldFixtureWorker(e *emitter, signalFile string) {
	backgroundCtx, cancel := context.WithTimeout(context.Background(), wakeupHoldFixtureLimit)
	background := &emitter{ctx: context.Background(), conn: e.conn, sid: e.sid}
	writeWakeupHoldFixtureMarker(signalFile+".ready", "ready")

	// This shell must outlive the Prompt cancellation that Stop sends.
	go func() {
		defer cancel()
		if !waitClaudeTerminalSignal(backgroundCtx, signalFile, "finish", "cancel") {
			writeWakeupHoldFixtureMarker(signalFile+".done", "done")
			return
		}
		signal, err := os.ReadFile(signalFile)
		if err != nil {
			_, _ = fmt.Fprintf(logOutput, "mock-agent: failed to read wakeup hold fixture signal: %v\n", err)
			writeWakeupHoldFixtureMarker(signalFile+".done", "done")
			return
		}
		value := strings.TrimSpace(string(signal))
		if value == "finish" {
			background.startDetachedBackgroundShell(
				acp.ToolCallId("wakeup-hold-shell"),
				"sleep 30",
				"Follow up after shell exit",
			)
			background.text("The unreported shell finished and I woke up.")
		}
		writeWakeupHoldFixtureMarker(signalFile+".done", "done")
	}()
}

func writeWakeupHoldFixtureMarker(path, value string) {
	if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
		_, _ = fmt.Fprintf(logOutput, "mock-agent: failed to write wakeup hold fixture marker: %v\n", err)
	}
}
