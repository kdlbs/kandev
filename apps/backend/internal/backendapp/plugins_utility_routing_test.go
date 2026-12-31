package backendapp

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/hostutility"
	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
)

type recordingPluginUtilityRunner struct {
	ids        []string
	firstErr   error
	firstBody  string
	secondBody string
}

func (r *recordingPluginUtilityRunner) ExecuteProfilePrompt(_ context.Context, profileID, _ string) (*hostutility.PromptResult, error) {
	r.ids = append(r.ids, profileID)
	if len(r.ids) == 1 {
		return &hostutility.PromptResult{Response: r.firstBody}, r.firstErr
	}
	return &hostutility.PromptResult{Response: r.secondBody, Model: "model-c2"}, nil
}

type routedPluginUtilityResolver struct {
	initial     agentruntime.ProfileExecution
	failures    int
	failureArgs []string
}

func (r *routedPluginUtilityResolver) ResolveExecutionDetails(context.Context, string, string) (agentruntime.ProfileExecution, error) {
	return r.initial, nil
}

func (r *routedPluginUtilityResolver) ResolveExecutionAfterFailure(
	_ context.Context, sessionID, profileID, current string, generation int64, failure *routingerr.Error,
) (agentruntime.ProfileExecution, error) {
	r.failures++
	r.failureArgs = append(r.failureArgs, sessionID, profileID, current)
	if r.failures > 1 || failure == nil || !failure.FallbackAllowed {
		return agentruntime.ProfileExecution{}, errors.New("unexpected fallback")
	}
	return agentruntime.ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: "candidate-2", AgentName: "codex-acp",
		RouteSessionID: sessionID, Generation: generation + 1,
		Profile: &agentsettingsmodels.AgentProfile{ID: "candidate-2", AgentID: "codex-acp", Model: "gpt-5"},
	}, nil
}

func TestPluginUtilityRoutesDynamicProfileAndFallsBackOnce(t *testing.T) {
	runner := &recordingPluginUtilityRunner{firstErr: errors.New("429 Too Many Requests"), secondBody: "second result"}
	resolver := &routedPluginUtilityResolver{initial: agentruntime.ProfileExecution{
		LogicalProfileID: "dynamic", ExecutionProfileID: "candidate-1", AgentName: "claude-acp",
		RouteSessionID: "utility:session-1", Generation: 7,
		Profile: &agentsettingsmodels.AgentProfile{ID: "candidate-1", AgentID: "claude-acp", Model: "claude-sonnet"},
	}}
	response, err := executePluginUtilityPrompt(context.Background(), resolver, runner, "dynamic", "prompt")
	if err != nil {
		t.Fatalf("executePluginUtilityPrompt() error = %v", err)
	}
	if response != "second result" {
		t.Fatalf("response = %q, want second result", response)
	}
	if len(runner.ids) != 2 || runner.ids[0] != "candidate-1" || runner.ids[1] != "candidate-2" {
		t.Fatalf("runner calls = %v, want concrete candidate sequence", runner.ids)
	}
	if resolver.failures != 1 || resolver.failureArgs[0] != "utility:session-1" ||
		resolver.failureArgs[1] != "dynamic" || resolver.failureArgs[2] != "candidate-1" {
		t.Fatalf("fallback attribution = %+v calls=%d", resolver.failureArgs, resolver.failures)
	}
}

func TestPluginUtilityFailsClosedOnPartialResult(t *testing.T) {
	runner := &recordingPluginUtilityRunner{firstErr: errors.New("429 Too Many Requests"), firstBody: "partial output"}
	resolver := &routedPluginUtilityResolver{initial: agentruntime.ProfileExecution{
		LogicalProfileID: "dynamic", ExecutionProfileID: "candidate-1", AgentName: "claude-acp",
		RouteSessionID: "utility:session-2", Generation: 3,
		Profile: &agentsettingsmodels.AgentProfile{ID: "candidate-1", AgentID: "claude-acp"},
	}}
	if _, err := executePluginUtilityPrompt(context.Background(), resolver, runner, "dynamic", "prompt"); err == nil {
		t.Fatal("partial result allowed a second provider invocation")
	}
	if len(runner.ids) != 1 {
		t.Fatalf("runner calls = %v, want one attempt", runner.ids)
	}
	if resolver.failures != 0 {
		t.Fatalf("partial result requested fallback %d times", resolver.failures)
	}
}
