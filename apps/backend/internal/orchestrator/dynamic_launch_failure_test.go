package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	agentruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime"
	dynamicruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// Launch failures raised by Kandev itself (workspace preparation, command
// validation, runtime detection, the local agentctl control plane) say nothing
// about the candidate's provider. They must reach the conductor unclassified,
// so no provider fallback suspends the candidate.
func TestDynamicLaunchFailuresFromKandevAreNotProviderFailures(t *testing.T) {
	for _, launchErr := range []error{
		errors.New("workspace is preparing: retry after the initial workspace launch completes"),
		errors.New("workspace reuse is unsafe: existing task environment is not attachable"),
		errors.New("workspace reuse is unsafe: load task environment while waiting: context deadline exceeded"),
		errors.New("validate agent command: agent command cannot be empty"),
		errors.New("detect native OpenCode runtime: read native OpenCode version: exit status 1"),
		errors.New(`detect native OpenCode runtime: read native OpenCode version: exit status 1; ` +
			`output: "Error: connect ECONNREFUSED 127.0.0.1:4096"`),
		errors.New(`failed to create execution: failed to create standalone instance: failed to create instance: ` +
			`Post "http://127.0.0.1:41044/api/v1/instances": dial tcp 127.0.0.1:41044: i/o timeout`),
		errors.New(`failed to create instance: Post "http://127.0.0.1:41044/api/v1/instances": ` +
			`dial tcp 127.0.0.1:41044: connect: connection refused`),
		errors.New("prepare workspace: git fetch: service temporarily unavailable"),
	} {
		t.Run(launchErr.Error(), func(t *testing.T) {
			err := launchDynamicDownstreamWithError(t, launchErr)
			if err == nil {
				t.Fatal("launch error was swallowed")
			}
			var classified *routingerr.Error
			if errors.As(err, &classified) {
				t.Fatalf("Kandev launch failure classified as provider %s (%s): %v", classified.Code, classified.ClassifierRule, err)
			}
		})
	}
}

// The agent process itself can still report a provider failure while it
// starts; that evidence keeps routing the launch.
func TestDynamicLaunchAgentStartupProviderFailureStillRoutes(t *testing.T) {
	startup := routingerr.NewAgentStartupFailure(routingerr.PhaseProcessStart, "claude-acp",
		errors.New("request to the provider API failed: ECONNREFUSED"))
	err := launchDynamicDownstreamWithError(t, fmt.Errorf("launch agent: %w", startup))
	var classified *routingerr.Error
	if !errors.As(err, &classified) || classified.Code != routingerr.CodeNetworkUnavailable {
		t.Fatalf("startup failure = %v, want a classified network_unavailable failure", err)
	}
}

func TestDynamicLaunchUnknownStartupFailureRemainsUnclassified(t *testing.T) {
	for _, phase := range []routingerr.Phase{routingerr.PhaseProcessStart, routingerr.PhaseSessionInit} {
		t.Run(string(phase), func(t *testing.T) {
			startup := routingerr.NewAgentStartupFailure(phase, "claude-acp",
				errors.New("unrecognized startup error"))
			err := launchDynamicDownstreamWithError(t, fmt.Errorf("launch agent: %w", startup))
			if !errors.Is(err, startup) {
				t.Fatalf("startup failure = %v, want the original startup error preserved", err)
			}
			var classified *routingerr.Error
			if errors.As(err, &classified) {
				t.Fatalf("unknown startup failure classified as provider %s: %v", classified.Code, err)
			}
		})
	}
}

// An error that already carries a classification keeps it.
func TestDynamicLaunchKeepsAnExistingClassification(t *testing.T) {
	existing := &routingerr.Error{
		Code: routingerr.CodeAuthRequired, Confidence: routingerr.ConfHigh, FallbackAllowed: true,
	}
	for _, enabled := range []bool{false, true} {
		err := launchDynamicDownstreamWithError(t, fmt.Errorf("launch agent: %w", existing), enabled)
		var classified *routingerr.Error
		if !errors.As(err, &classified) || classified != existing {
			t.Fatalf("classified launch failure = %v, want the original classification preserved", err)
		}
	}
}

func TestDynamicLaunchKeywordFallbackAcceptsTrustedStartupWrappers(t *testing.T) {
	for _, tc := range []struct {
		wrapper string
		phase   routingerr.Phase
	}{
		{"failed to start agent", routingerr.PhaseProcessStart},
		{"failed to initialize ACP", routingerr.PhaseSessionInit},
	} {
		t.Run(tc.wrapper, func(t *testing.T) {
			startup := routingerr.NewAgentStartupFailure(tc.phase, "provider-test",
				fmt.Errorf("%s: %w", tc.wrapper, errors.New("Error: capacity busy")))
			err := launchDynamicDownstreamWithError(t, startup, true)
			var classified *routingerr.Error
			if !errors.As(err, &classified) || classified.Code != routingerr.CodeProviderUnavailable {
				t.Fatalf("trusted startup diagnostic did not reach keyword fallback: %v", err)
			}
		})
	}
}

func TestDynamicLaunchKeywordFallbackPreservesAdmission(t *testing.T) {
	for _, tc := range []struct {
		name, diagnostic string
		enabled          bool
		trusted          bool
	}{
		{"OFF", "failed to start agent: Error: capacity busy", false, true},
		{"prose", "failed to start agent: capacity busy", true, true},
		{"quoted", `failed to start agent: Error: "capacity busy"`, true, true},
		{"negated", "failed to start agent: Error: not capacity busy", true, true},
		{"oversize", "failed to start agent: Error: capacity busy " + strings.Repeat("x", 1024), true, true},
		{"internal", "failed to start agent: Error: capacity busy", true, false},
		{"wrong stage", "failed to initialize ACP: Error: capacity busy", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := errors.New(tc.diagnostic)
			if tc.trusted {
				err = routingerr.NewAgentStartupFailure(routingerr.PhaseProcessStart, "provider-test", err)
			}
			got := classifyDynamicLaunchFailure(err, "profile-test", tc.enabled)
			var classified *routingerr.Error
			if errors.As(got, &classified) {
				t.Fatalf("inadmissible startup diagnostic classified: %v", got)
			}
		})
	}
	known := routingerr.NewAgentStartupFailure(routingerr.PhaseSessionInit, "provider-test",
		errors.New("failed to initialize ACP: API Error: service temporarily unavailable"))
	var classified *routingerr.Error
	if !errors.As(classifyDynamicLaunchFailure(known, "profile-test", true), &classified) ||
		strings.HasPrefix(classified.ClassifierRule, "keyword_context.") {
		t.Fatal("existing known rule did not retain priority")
	}
}

// Provider rules are keyed by agent type, so startup classification must use
// the agent type carried by the startup failure, not the execution profile id.
func TestDynamicLaunchStartupClassifiesByStartupAgentType(t *testing.T) {
	const usageLimit = "Error: 5 hour usage limit reached"
	startup := routingerr.NewAgentStartupFailure(routingerr.PhaseProcessStart, "opencode-acp", errors.New(usageLimit))
	got := classifyDynamicLaunchFailure(startup, "profile-uuid-1")
	var classified *routingerr.Error
	if !errors.As(got, &classified) || classified.ClassifierRule != "opencode.stderr.usage_limit.v1" ||
		classified.Code != routingerr.CodeQuotaLimited {
		t.Fatalf("startup failure = %v, want the opencode-acp usage limit rule", got)
	}
}

// Without an agent type on the startup failure the execution profile id is
// the fallback attribution.
func TestDynamicLaunchStartupFallsBackToExecutionProfileID(t *testing.T) {
	const usageLimit = "Error: 5 hour usage limit reached"
	startup := routingerr.NewAgentStartupFailure(routingerr.PhaseProcessStart, "", errors.New(usageLimit))
	var classified *routingerr.Error
	if !errors.As(classifyDynamicLaunchFailure(startup, "opencode-acp"), &classified) ||
		classified.ClassifierRule != "opencode.stderr.usage_limit.v1" {
		t.Fatal("empty startup agent type did not fall back to the execution profile id")
	}
	if got := classifyDynamicLaunchFailure(startup, "profile-uuid-1"); errors.As(got, &classified) &&
		classified.ClassifierRule == "opencode.stderr.usage_limit.v1" {
		t.Fatalf("provider rule matched an unrelated fallback id: %v", got)
	}
}

func launchDynamicDownstreamWithError(t *testing.T, launchErr error, keywordEnabled ...bool) error {
	t.Helper()
	ctx := context.Background()
	const (
		taskID    = "task-dynamic-launch-kandev-failure"
		sessionID = "session-dynamic-launch-kandev-failure"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateStarting)
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	agentManager := &mockAgentManager{
		launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			return nil, launchErr
		},
	}
	svc := createTestServiceWithScheduler(repo, newMockStepGetter(), taskRepo, agentManager)
	svc.config.ProviderKeywordContext = len(keywordEnabled) != 0 && keywordEnabled[0]
	engine := dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo))
	svc.SetProfileExecutionResolver(agentruntime.NewProfileExecutionResolver(nil, engine, true))
	decision := seedClaimedDynamicRoute(t, ctx, repo, engine, sessionID, "")

	downstream := &dynamicTaskDownstream{
		service:   svc,
		task:      &v1.Task{ID: taskID, WorkspaceID: "ws1", Description: "test"},
		sessionID: sessionID,
		options:   executor.LaunchOptions{AgentProfileID: "candidate-1", StartAgent: true},
	}
	_, err := downstream.Launch(ctx, dynamicruntime.DownstreamLaunch{
		ExecutionProfileID: "candidate-1",
		Decision:           decision,
	})
	return err
}
