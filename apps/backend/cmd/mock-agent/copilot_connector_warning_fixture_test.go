package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	acp "github.com/coder/acp-go-sdk"
)

type recordedFrame struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type recordedNativeWarning struct {
	SessionID string `json:"sessionId"`
	Type      string `json:"type"`
	Data      struct {
		WarningType string `json:"warningType"`
		Message     string `json:"message"`
	} `json:"data"`
}

func readRecordedFrames(t *testing.T, path string) []recordedFrame {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open frames: %v", err)
	}
	defer func() { _ = file.Close() }()
	var frames []recordedFrame
	decoder := json.NewDecoder(file)
	for {
		var frame recordedFrame
		if err := decoder.Decode(&frame); err != nil {
			if errors.Is(err, io.EOF) {
				return frames
			}
			t.Fatalf("decode frame: %v", err)
		}
		frames = append(frames, frame)
	}
}

func assertNativeWarningFrame(t *testing.T, frame recordedFrame, sessionID, warningType, message string) {
	t.Helper()
	if frame.Method != copilotNativeFixtureMethod {
		t.Fatalf("frame method = %q, want %q", frame.Method, copilotNativeFixtureMethod)
	}
	var warning recordedNativeWarning
	if err := json.Unmarshal(frame.Params, &warning); err != nil {
		t.Fatalf("decode native warning: %v", err)
	}
	if warning.SessionID != sessionID || warning.Type != copilotNativeTypeWarning ||
		warning.Data.WarningType != warningType || warning.Data.Message != message {
		t.Fatalf("native warning = %+v, want %q/%q", warning, warningType, message)
	}
}

func assertEchoUpdate(t *testing.T, update acp.SessionNotification, sessionID, message string) {
	t.Helper()
	chunk := update.Update.AgentMessageChunk
	want := "Warning: " + message
	if string(update.SessionId) != sessionID || chunk == nil || chunk.MessageId != nil ||
		chunk.Content.Text == nil || chunk.Content.Text.Text != want {
		t.Fatalf("echo update = %+v, want %q", update, want)
	}
}

func TestCopilotConnectorWarningStartupPrecedesSkillBudgetPair(t *testing.T) {
	t.Setenv(copilotSkillBudgetFixtureEnv, "true")
	const sessionID = acp.SessionId("copilot-connector-session")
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

	if err := agent.emitCopilotSkillBudgetStartupPair(sessionID); err != nil {
		t.Fatalf("emit startup pairs: %v", err)
	}
	if len(updater.updates) != 2 {
		t.Fatalf("echo updates = %d, want two", len(updater.updates))
	}

	frames := readRecordedFrames(t, path)
	if len(frames) != 2 {
		t.Fatalf("native frames = %d, want two", len(frames))
	}
	assertNativeWarningFrame(t, frames[0], string(sessionID), copilotConnectorWarningType,
		copilotConnectorMessage)
	assertNativeWarningFrame(t, frames[1], string(sessionID), copilotSkillBudgetWarningType,
		copilotSkillBudgetFirstMessage)
	assertEchoUpdate(t, updater.updates[0], string(sessionID), copilotConnectorMessage)
	assertEchoUpdate(t, updater.updates[1], string(sessionID), copilotSkillBudgetFirstMessage)
}
