package backendapp

import (
	"context"
	"testing"

	orchestratorexecutor "github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
)

func TestBuildLifecycleLaunchRequestForwardsDurableStatePin(t *testing.T) {
	called := false
	keepFn := func(context.Context) ([]string, error) {
		called = true
		return []string{"hash"}, nil
	}
	got := buildLifecycleLaunchRequest(&orchestratorexecutor.LaunchAgentRequest{
		StateLayout:              "durable_state_v1",
		StateLayoutKnown:         true,
		DurableStateKeepHashesFn: keepFn,
		PersistStateLayout: func(context.Context, string) error {
			return nil
		},
	}, "/workspace", "office-profile")
	if got.StateLayout != "durable_state_v1" || !got.StateLayoutKnown {
		t.Fatalf("layout = %q known=%v", got.StateLayout, got.StateLayoutKnown)
	}
	if got.PersistStateLayout == nil || got.DurableStateKeepHashesFn == nil {
		t.Fatal("durable state callbacks were not forwarded")
	}
	if _, err := got.DurableStateKeepHashesFn(context.Background()); err != nil || !called {
		t.Fatalf("keep hashes callback was not forwarded: %v", err)
	}
}
