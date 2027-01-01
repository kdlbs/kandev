package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

func TestWakeupHoldFixtureSignal(t *testing.T) {
	if _, ok := scenarioRegistry["wakeup-hold"]; !ok {
		t.Fatal("wakeup-hold scenario is not registered")
	}

	tests := []struct {
		name        string
		signal      string
		wantMessage string
	}{
		{
			name:        "finish emits a generation-zero wakeup after prompt cancellation",
			signal:      "finish",
			wantMessage: "The unreported shell finished and I woke up.",
		},
		{name: "cleanup cancellation does not emit a wakeup", signal: "cancel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signalFile := filepath.Join(t.TempDir(), "signal")
			t.Setenv(mockWakeupHoldSignalEnv, signalFile)
			promptCtx, cancelPrompt := context.WithCancel(context.Background())
			defer cancelPrompt()

			updater := &wakeupHoldFixtureUpdater{
				text:     make(chan string, 2),
				toolCall: make(chan string, 1),
			}
			registered := false
			e := &emitter{
				ctx:  promptCtx,
				conn: updater,
				sid:  acp.SessionId("wakeup-hold-fixture"),
				registerDetachedWork: func(_ acp.SessionId, _ context.CancelFunc) func() {
					registered = true
					return func() {}
				},
			}
			promptDone := make(chan struct{})
			go func() {
				scenarioWakeupHold(e)
				close(promptDone)
			}()
			t.Cleanup(func() {
				if _, err := os.Stat(signalFile + ".done"); errors.Is(err, os.ErrNotExist) {
					if writeErr := os.WriteFile(signalFile, []byte("cancel"), 0o600); writeErr != nil {
						t.Errorf("cancel wakeup fixture worker during cleanup: %v", writeErr)
					}
				}
			})

			if got := receiveWakeupHoldFixtureText(t, updater.text); got != "Background shell is waiting to finish." {
				t.Fatalf("initial fixture text = %q", got)
			}
			cancelPrompt()
			select {
			case <-promptDone:
			case <-time.After(time.Second):
				t.Fatal("prompt fixture did not stop after cancellation")
			}
			waitForWakeupHoldFixtureMarker(t, signalFile+".prompt-done")
			if registered {
				t.Fatal("fixture registered the surviving shell as cancellable detached work")
			}

			if err := os.WriteFile(signalFile, []byte(tt.signal), 0o600); err != nil {
				t.Fatal(err)
			}
			waitForWakeupHoldFixtureMarker(t, signalFile+".done")
			if tt.wantMessage == "" {
				if len(updater.text) != 0 {
					t.Fatalf("cleanup emitted a wakeup: %q", <-updater.text)
				}
				if len(updater.toolCall) != 0 {
					t.Fatalf("cleanup emitted a tool call: %q", <-updater.toolCall)
				}
				return
			}
			select {
			case title := <-updater.toolCall:
				if title != "Follow up after shell exit" {
					t.Fatalf("tool call title = %q", title)
				}
			case <-time.After(time.Second):
				t.Fatal("finish signal did not emit the tool call used by the blocked-wakeup alert")
			}
			if got := receiveWakeupHoldFixtureText(t, updater.text); got != tt.wantMessage {
				t.Fatalf("wakeup text = %q, want %q", got, tt.wantMessage)
			}
		})
	}
}

type wakeupHoldFixtureUpdater struct {
	text     chan string
	toolCall chan string
}

func (u *wakeupHoldFixtureUpdater) SessionUpdate(_ context.Context, notification acp.SessionNotification) error {
	if chunk := notification.Update.AgentMessageChunk; chunk != nil && chunk.Content.Text != nil {
		u.text <- chunk.Content.Text.Text
	}
	if call := notification.Update.ToolCall; call != nil {
		u.toolCall <- call.Title
	}
	return nil
}

func (*wakeupHoldFixtureUpdater) RequestPermission(
	context.Context,
	acp.RequestPermissionRequest,
) (acp.RequestPermissionResponse, error) {
	return acp.RequestPermissionResponse{}, nil
}

func receiveWakeupHoldFixtureText(t *testing.T, messages <-chan string) string {
	t.Helper()
	select {
	case message := <-messages:
		return message
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for fixture text")
		return ""
	}
}

func waitForWakeupHoldFixtureMarker(t *testing.T, path string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !waitClaudeTerminalSignal(ctx, path, "done") {
		t.Fatalf("timed out waiting for fixture marker %q", path)
	}
}
