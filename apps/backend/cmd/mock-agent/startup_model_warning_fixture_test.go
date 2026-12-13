package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

func TestStartupModelWarningWaitsForProjection(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "projected")
	t.Setenv(startupModelWarningFixtureEnv, "hidden")
	t.Setenv("E2E_MOCK_STARTUP_MODEL_WARNING_RELEASE", marker)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		updates := newCapturingUpdater()
		agent := mockAgent{conn: updates, startupModelWarningResumed: map[acp.SessionId]bool{"resume": true}}
		done := make(chan error, 1)
		go func() { done <- agent.emitStartupModelWarningFixture(ctx, "resume") }()
		<-updates.anySeen
		time.Sleep(time.Second)
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("model response released before projection: %v", err)
		default:
		}
		if err := os.WriteFile(marker, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}
