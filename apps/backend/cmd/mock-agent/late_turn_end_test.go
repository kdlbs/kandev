package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	wire "github.com/coder/acp-go-sdk/experimental/v2"
)

func TestPreviewLateTurnEndIgnoresCancelUntilReleased(t *testing.T) {
	stageFile := filepath.Join(t.TempDir(), "stage")
	t.Setenv(lateTurnEndFileEnv, stageFile)
	client := startPreviewTestClient(t)
	session := client.newSession()
	if _, err := client.prompt(session, lateTurnEndCommand); err != nil {
		t.Fatalf("prompt: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := client.conn.SendNotification(ctx, "session/cancel",
		wire.CancelSessionNotification{SessionID: session}); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	setStage := func(stage string) {
		t.Helper()
		if err := os.WriteFile(stageFile, []byte(stage), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	waitForTool := func(status string) {
		t.Helper()
		for {
			update, ok := client.nextUpdate(5 * time.Second)
			if !ok {
				t.Fatalf("no tool update with status %q", status)
			}
			if state, isState := update.(*wire.StateUpdate); isState && state.State == wire.StateIdle {
				t.Fatal("the turn ended before its release")
			}
			if tool, isTool := update.(*wire.ToolCallUpdate); isTool {
				if got, _ := tool.Status.Get(); got != status {
					t.Fatalf("tool status = %q, want %q", got, status)
				}
				return
			}
		}
	}
	setStage(lateTurnEndOutputStage)
	waitForTool("in_progress")
	setStage(lateTurnEndEndStage)
	waitForTool("completed")
	for {
		update, ok := client.nextUpdate(5 * time.Second)
		if !ok {
			t.Fatal("the released turn did not end")
		}
		if state, isState := update.(*wire.StateUpdate); isState && state.State == wire.StateIdle {
			return
		}
	}
}
