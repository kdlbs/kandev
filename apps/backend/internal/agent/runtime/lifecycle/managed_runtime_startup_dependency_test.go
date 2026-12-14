package lifecycle

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	agentctltypes "github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
)

func managedRuntimeDependencyETargetEvidence(generation uint64) *agentctltypes.ManagedStartupEvidence {
	exitCode := 1
	return &agentctltypes.ManagedStartupEvidence{
		ProcessGeneration: generation, ExitDisposition: agentctltypes.ManagedStartupExitOrdinary,
		ExitCode: &exitCode, NPMCode: "ETARGET", CollectionComplete: true,
		NPMDiagnosticPresent: true, NPMDiagnosticComplete: true,
	}
}

func seedManagedRuntimeStartupGeneration(t *testing.T, execution *AgentExecution, mock *restartMockAgentctlServer) {
	t.Helper()
	client, release := execution.AcquireAgentCtlClient()
	if _, err := client.Start(context.Background()); err != nil {
		release()
		t.Fatalf("seed process generation: %v", err)
	}
	release()
	mock.mu.Lock()
	mock.httpActions = nil
	mock.stderrLines = []string{
		"npm error code ETARGET",
		"npm error notarget No matching version found for @anthropic-ai/claude-agent-sdk@0.3.328.",
	}
	mock.mu.Unlock()
}

func TestManagedRuntimeDependencyETargetFailureOnBothStartsKeepsResolutionCode(t *testing.T) {
	mgr, execution, mock, agentConfig := newManagedRuntimeRetryFixture(t, false)
	seedManagedRuntimeStartupGeneration(t, execution, mock)
	mock.mu.Lock()
	mock.initializeError = "replacement agent exited before ACP initialize"
	mock.initializeStartupEvidence = managedRuntimeDependencyETargetEvidence(2)
	mock.mu.Unlock()

	attempted, err := mgr.retryManagedRuntimeStartup(
		context.Background(), execution,
		managedACPInitializeEvidenceFailure("initial dependency ETARGET", managedRuntimeDependencyETargetEvidence(1)),
		agentConfig, "", nil, nil,
	)
	var startupErr *routingerr.ManagedRuntimeStartupError
	if !attempted || !errors.As(err, &startupErr) {
		t.Fatalf("recovery result = (%v, %v), want a terminal startup error after one retry", attempted, err)
	}
	if startupErr.Code != routingerr.CodeManagedRuntimeNpmResolution || startupErr.Reason != "npm_resolution" ||
		startupErr.Attempts != 2 || startupErr.NPMCode != "ETARGET" {
		t.Fatalf("startup error = (%+v), want dependency resolution ETARGET after two attempts", startupErr)
	}
	if got := mock.getHTTPActions(); !slices.Equal(got, []string{"stop", "configure", "start"}) {
		t.Fatalf("HTTP actions = %#v, want exactly one replacement start", got)
	}
	if execution.StartupFailureAttempts != 2 || execution.StartupFailureNPMCode != "ETARGET" ||
		execution.FailureCode != string(routingerr.CodeManagedRuntimeNpmResolution) {
		t.Fatalf("failure metadata = code %q, attempts %d, npm %q", execution.FailureCode, execution.StartupFailureAttempts, execution.StartupFailureNPMCode)
	}
	if slices.Contains(execution.AgentArgs, managedRuntimePreferOfflineArg) || !slices.Contains(execution.AgentArgs, "--prefer-online") {
		t.Fatalf("replacement args = %#v, want online preference", execution.AgentArgs)
	}
}

func TestManagedRuntimeOnlineDependencyETargetDoesNotRetry(t *testing.T) {
	mgr, execution, mock, agentConfig := newManagedRuntimeRetryFixture(t, false)
	seedManagedRuntimeStartupGeneration(t, execution, mock)
	for i, arg := range execution.AgentArgs {
		if arg == managedRuntimePreferOfflineArg {
			execution.AgentArgs[i] = "--prefer-online"
		}
	}

	attempted, err := mgr.retryManagedRuntimeStartup(
		context.Background(), execution,
		managedACPInitializeEvidenceFailure("initial dependency ETARGET", managedRuntimeDependencyETargetEvidence(1)),
		agentConfig, "", nil, nil,
	)
	var startupErr *routingerr.ManagedRuntimeStartupError
	if !attempted || !errors.As(err, &startupErr) {
		t.Fatalf("recovery result = (%v, %v), want a classified terminal failure", attempted, err)
	}
	if startupErr.Code != routingerr.CodeManagedRuntimeNpmResolution || startupErr.Reason != "npm_resolution" ||
		startupErr.Attempts != 1 || startupErr.NPMCode != "ETARGET" {
		t.Fatalf("startup error = (%+v), want dependency resolution ETARGET without a retry", startupErr)
	}
	if got := mock.getHTTPActions(); len(got) != 0 {
		t.Fatalf("HTTP actions = %#v, want no retry for an already-online command", got)
	}
}

func TestManagedRuntimeDependencyETargetRequiresStableExactVersion(t *testing.T) {
	for _, packageSpec := range []string{"dependency@1.2.3-beta.1", "dependency@^1.2.3", "dependency@latest"} {
		t.Run(packageSpec, func(t *testing.T) {
			mgr, execution, mock, agentConfig := newManagedRuntimeRetryFixture(t, false)
			seedManagedRuntimeStartupGeneration(t, execution, mock)
			mock.mu.Lock()
			mock.stderrLines = []string{
				"npm error code ETARGET",
				"npm error notarget No matching version found for " + packageSpec,
			}
			mock.mu.Unlock()

			initialErr := managedACPInitializeEvidenceFailure(
				"initial dependency ETARGET", managedRuntimeDependencyETargetEvidence(1),
			)
			attempted, err := mgr.retryManagedRuntimeStartup(
				context.Background(), execution, initialErr, agentConfig, "", nil, nil,
			)
			if attempted || !errors.Is(err, initialErr) {
				t.Fatalf("recovery result = (%v, %v), want no retry for %q", attempted, err, packageSpec)
			}
			if got := mock.getHTTPActions(); len(got) != 0 {
				t.Fatalf("HTTP actions = %#v, want no retry for %q", got, packageSpec)
			}
		})
	}
}
