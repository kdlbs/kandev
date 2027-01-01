package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

func TestCopilotSkillBudgetFixtureEmitsNativePair(t *testing.T) {
	t.Setenv(copilotSkillBudgetFixtureEnv, "true")
	const sessionID = acp.SessionId("copilot-skill-budget-session")
	updater := &recordingSessionUpdater{}
	output, err := os.Create(filepath.Join(t.TempDir(), "frames.jsonl"))
	if err != nil {
		t.Fatalf("create frame file: %v", err)
	}
	defer func() { _ = output.Close() }()
	agent := &mockAgent{
		conn: updater, rawOut: newSerializedACPWriter(output),
		copilotSkillBudgetSubscribed: true,
	}

	if err := agent.emitCopilotNativeWarningPair(sessionID, copilotSkillBudgetWarningType,
		copilotSkillBudgetFirstMessage); err != nil {
		t.Fatalf("emit pair: %v", err)
	}

	if len(updater.updates) != 1 {
		t.Fatalf("echo updates = %d, want one", len(updater.updates))
	}
	chunk := updater.updates[0].Update.AgentMessageChunk
	wantEcho := "Warning: " + copilotSkillBudgetFirstMessage
	if chunk == nil || chunk.MessageId != nil || chunk.Content.Text == nil ||
		chunk.Content.Text.Text != wantEcho {
		t.Fatalf("echo frame = %+v, want %q", chunk, wantEcho)
	}

	if _, err := output.Seek(0, 0); err != nil {
		t.Fatalf("seek frames: %v", err)
	}
	var envelope struct {
		Method string `json:"method"`
		Params struct {
			SessionID string `json:"sessionId"`
			Type      string `json:"type"`
			Data      struct {
				WarningType string `json:"warningType"`
				Message     string `json:"message"`
			} `json:"data"`
		} `json:"params"`
	}
	if err := json.NewDecoder(output).Decode(&envelope); err != nil {
		t.Fatalf("decode native frame: %v", err)
	}
	if envelope.Method != copilotNativeFixtureMethod ||
		envelope.Params.SessionID != string(sessionID) ||
		envelope.Params.Type != copilotNativeTypeWarning ||
		envelope.Params.Data.WarningType != copilotSkillBudgetWarningType ||
		envelope.Params.Data.Message != copilotSkillBudgetFirstMessage {
		t.Fatalf("native frame = %+v", envelope)
	}
}

func TestCopilotSkillBudgetSubscriptionRequested(t *testing.T) {
	withWarning := acp.ClientCapabilities{Meta: map[string]any{
		copilotCapabilityMetaKey: map[string]any{
			"events": []string{copilotNativeTypeCompactionStart, copilotNativeTypeWarning},
		},
	}}
	if !copilotSkillBudgetSubscriptionRequested(withWarning) {
		t.Fatal("warning subscription was not recognized")
	}
	withoutWarning := acp.ClientCapabilities{Meta: map[string]any{
		copilotCapabilityMetaKey: map[string]any{
			"events": []string{copilotNativeTypeCompactionStart, copilotNativeTypeUsage},
		},
	}}
	if copilotSkillBudgetSubscriptionRequested(withoutWarning) {
		t.Fatal("warning subscription was inferred without the event")
	}
	if copilotSkillBudgetSubscriptionRequested(acp.ClientCapabilities{}) {
		t.Fatal("warning subscription was inferred without copilot capabilities")
	}
}

func TestCopilotSkillBudgetIdlePairsEmitBothWarnings(t *testing.T) {
	t.Setenv(copilotSkillBudgetFixtureEnv, "true")
	signalPath := filepath.Join(t.TempDir(), "skill-budget-idle.signal")
	t.Setenv(copilotSkillBudgetSignalEnv, signalPath)
	if err := os.WriteFile(signalPath, []byte("idle"), 0o600); err != nil {
		t.Fatalf("write fixture signal: %v", err)
	}
	const sessionID = acp.SessionId("copilot-skill-budget-idle")
	updater := &recordingSessionUpdater{}
	path := filepath.Join(t.TempDir(), "frames.jsonl")
	output, err := os.Create(path)
	if err != nil {
		t.Fatalf("create frame file: %v", err)
	}
	defer func() { _ = output.Close() }()
	agent := &mockAgent{
		conn: updater, rawOut: newSerializedACPWriter(output),
		copilotSkillBudgetSubscribed: true,
	}

	agent.emitCopilotSkillBudgetIdlePairs(context.Background(), sessionID)

	if len(updater.updates) != 2 {
		t.Fatalf("echo updates = %d, want two", len(updater.updates))
	}
	frames := readRecordedFrames(t, path)
	if len(frames) != 2 {
		t.Fatalf("native frames = %d, want two", len(frames))
	}
	assertNativeWarningFrame(t, frames[0], string(sessionID), copilotSkillBudgetWarningType,
		copilotSkillBudgetFirstMessage)
	assertEchoUpdate(t, updater.updates[0], string(sessionID), copilotSkillBudgetFirstMessage)
	assertNativeWarningFrame(t, frames[1], string(sessionID), copilotSkillBudgetWarningType,
		copilotSkillBudgetLaterMessage)
	assertEchoUpdate(t, updater.updates[1], string(sessionID), copilotSkillBudgetLaterMessage)
}

func TestCopilotSkillBudgetSignalGatesIdlePairs(t *testing.T) {
	t.Setenv(copilotSkillBudgetFixtureEnv, "true")
	signalPath := filepath.Join(t.TempDir(), "skill-budget.signal")
	t.Setenv(copilotSkillBudgetSignalEnv, signalPath)
	agent := &mockAgent{}
	released := make(chan bool, 1)
	go func() {
		released <- agent.waitForCopilotSkillBudgetSignal(context.Background())
	}()
	select {
	case <-released:
		t.Fatal("idle reports were released before the fixture signal")
	case <-time.After(100 * time.Millisecond):
	}
	if err := os.WriteFile(signalPath, []byte("idle"), 0o600); err != nil {
		t.Fatalf("write fixture signal: %v", err)
	}
	select {
	case ok := <-released:
		if !ok {
			t.Fatal("fixture signal did not release idle reports")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the fixture signal")
	}
}

func TestCopilotSkillBudgetSetupSignalGatesSetupReply(t *testing.T) {
	signalPath := filepath.Join(t.TempDir(), "skill-budget-setup.signal")
	t.Setenv(copilotSkillBudgetSetupSignalEnv, signalPath)
	agent := &mockAgent{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	released := make(chan bool, 1)
	go func() {
		defer close(done)
		released <- agent.waitForCopilotSkillBudgetSetupSignal(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("setup signal waiter did not stop")
		}
	})
	select {
	case <-released:
		t.Fatal("setup reply was released before the fixture signal")
	case <-time.After(100 * time.Millisecond):
	}
	if err := os.WriteFile(signalPath, []byte("ready"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-released:
		if !ok {
			t.Fatal("fixture signal did not release setup reply")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the fixture signal")
	}
}
