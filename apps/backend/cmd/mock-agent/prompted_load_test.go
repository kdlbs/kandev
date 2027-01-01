package main

import (
	"fmt"
	"os"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

func TestLoadRequiresAPromptedSession(t *testing.T) {
	t.Setenv(requirePromptedLoadEnv, "true")
	// The marker lives in the shared temp directory, whose override variables
	// differ by platform, so the identity is unique and the marker is removed.
	sid := acp.SessionId(fmt.Sprintf("mock-session-prompted-load-%d-%d", os.Getpid(), time.Now().UnixNano()))
	t.Cleanup(func() { _ = os.Remove(promptedMarkerPath(sid)) })

	if err := unsavedSessionLoadError(sid); err == nil {
		t.Fatal("a conversation without a prompt must not load")
	}
	recordPromptedSession(sid)
	if err := unsavedSessionLoadError(sid); err != nil {
		t.Fatalf("a prompted conversation must load: %v", err)
	}
}
