package backendapp

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/lifecycle"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/automation"
	orchestratorexecutor "github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// interruptedStartupClient wraps the production lifecycle adapter so the test
// can hold a cancelled startup result and both sides of its cleanup across a
// service replacement.
type interruptedStartupClient struct {
	orchestratorexecutor.AgentManagerClient
	orchestratorexecutor.ExecutorTypeCapabilities
	orchestratorexecutor.ExecutorExecutionRuntimeAdmission
	startEntered     chan<- struct{}
	releaseStart     <-chan struct{}
	firstStartResult chan<- error
	stopEntered      chan<- struct{}
	releaseStop      <-chan struct{}
	stopFinished     chan<- struct{}
	launchEntered    chan<- struct{}
	releaseLaunch    <-chan struct{}
	startOnce        sync.Once
	stopOnce         sync.Once
	launchOnce       sync.Once
}

func (c *interruptedStartupClient) StartAgentProcess(ctx context.Context, executionID string) error {
	if c.startEntered != nil {
		c.startOnce.Do(func() { close(c.startEntered) })
	}
	err := c.AgentManagerClient.StartAgentProcess(ctx, executionID)
	if c.firstStartResult != nil {
		c.firstStartResult <- err
	}
	if c.releaseStart != nil {
		<-c.releaseStart
	}
	return err
}

func (c *interruptedStartupClient) StopAgentWithReason(
	ctx context.Context,
	executionID, reason string,
	force bool,
) error {
	if c.stopEntered == nil || reason != lifecycle.StopReasonAgentBootstrapFailed {
		return c.AgentManagerClient.StopAgentWithReason(ctx, executionID, reason, force)
	}
	c.stopOnce.Do(func() { close(c.stopEntered) })
	if c.releaseStop != nil {
		<-c.releaseStop
	}
	err := c.AgentManagerClient.StopAgentWithReason(ctx, executionID, reason, force)
	if c.stopFinished != nil {
		close(c.stopFinished)
	}
	return err
}

func (c *interruptedStartupClient) LaunchAgent(
	ctx context.Context,
	request *orchestratorexecutor.LaunchAgentRequest,
) (*orchestratorexecutor.LaunchAgentResponse, error) {
	if c.launchEntered != nil {
		c.launchOnce.Do(func() { close(c.launchEntered) })
		if c.releaseLaunch != nil {
			<-c.releaseLaunch
		}
	}
	return c.AgentManagerClient.LaunchAgent(ctx, request)
}

// @covers AC-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002.1 AC-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002.2 AC-PLATFORM-SHUTDOWN-TURN-FAILURE-SUPPRESSION-002.3
func TestResumeAfterInterruptedBackgroundStartup(t *testing.T) {
	f := newWorkspaceSlotRuntimeFixture(t)
	f.h.taskSvc.SetExecutorIdentityResolver(func(_ context.Context, id string) (authn.Identity, bool) {
		return authn.Identity{UserID: id, Role: authn.RoleMember}, id == "collaborator" || id == "owner"
	})
	healthGate := make(chan struct{})
	healthEntered := make(chan struct{}, 1)
	var healthOnce sync.Once
	openHealthGate := func() { healthOnce.Do(func() { close(healthGate) }) }
	t.Cleanup(openHealthGate)
	f.server.GateHealth(healthGate, healthEntered)

	releaseStart := make(chan struct{})
	firstStartResult := make(chan error, 1)
	startEntered := make(chan struct{})
	stopEntered := make(chan struct{})
	releaseStop := make(chan struct{})
	stopFinished := make(chan struct{})
	var releaseStartOnce, releaseStopOnce sync.Once
	releaseOldStart := func() { releaseStartOnce.Do(func() { close(releaseStart) }) }
	releaseOldStop := func() { releaseStopOnce.Do(func() { close(releaseStop) }) }
	t.Cleanup(func() {
		releaseOldStart()
		releaseOldStop()
		openHealthGate()
	})
	oldClient := &interruptedStartupClient{
		AgentManagerClient:                f.adapter,
		ExecutorTypeCapabilities:          f.adapter,
		ExecutorExecutionRuntimeAdmission: f.adapter,
		startEntered:                      startEntered,
		releaseStart:                      releaseStart,
		firstStartResult:                  firstStartResult,
		stopEntered:                       stopEntered,
		releaseStop:                       releaseStop,
		stopFinished:                      stopFinished,
	}
	automated, dispatched := backgroundSlotServices(t, f, oldClient)
	enabled := true
	definition, err := automated.CreateAutomation(sharedMCPContext("collaborator"), &automation.CreateAutomationRequest{WorkspaceID: "shared-mcp-workspace", Name: "Interrupted startup", Prompt: "Check the workspace credential", AgentProfileID: f.agentProfileID, ExecutorProfileID: f.profile.ID, TaskMode: automation.TaskModeAutomationRun, RepositoryMode: automation.RepositoryModeNone, ContinuationPolicy: automation.ContinuationPolicyNewTask, Enabled: &enabled})
	require.NoError(t, err)
	triggered, err := automated.FireTrigger(context.Background(), definition.ID, "", automation.TriggerTypeManual, nil, automation.DedupBinding{})
	require.NoError(t, err)
	require.NotEmpty(t, triggered.RunID)
	var run *automation.AutomationRun
	require.Eventually(t, func() bool {
		run, err = automated.GetRun(sharedMCPContext("collaborator"), triggered.RunID)
		return err == nil && run != nil && run.SessionID != ""
	}, 10*time.Second, 20*time.Millisecond)
	require.NotEmpty(t, run.TaskID)
	select {
	case <-startEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("initial startup never entered process start")
	}
	select {
	case <-healthEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("initial startup never reached agentctl readiness")
	}
	require.Equal(t, 1, f.backend.CreateCount())

	require.NoError(t, dispatched.Stop())
	require.NoError(t, f.manager.Stop())
	var interruptedErr error
	select {
	case interruptedErr = <-firstStartResult:
	case <-time.After(10 * time.Second):
		t.Fatal("cancelled initial startup never returned")
	}
	require.ErrorIs(t, interruptedErr, context.Canceled,
		"shutdown must cancel the process start rather than complete it")

	restartBackgroundSlotRuntime(t, f)
	openHealthGate()
	launchEntered := make(chan struct{})
	releaseLaunch := make(chan struct{})
	var releaseLaunchOnce sync.Once
	releaseReplacement := func() { releaseLaunchOnce.Do(func() { close(releaseLaunch) }) }
	t.Cleanup(releaseReplacement)
	newClient := &interruptedStartupClient{
		AgentManagerClient:                f.adapter,
		ExecutorTypeCapabilities:          f.adapter,
		ExecutorExecutionRuntimeAdmission: f.adapter,
		launchEntered:                     launchEntered,
		releaseLaunch:                     releaseLaunch,
	}
	_, recovered := backgroundSlotServices(t, f, newClient)

	// Let the retired launch observe its cancellation before recovery starts.
	releaseOldStart()
	select {
	case <-stopEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("interrupted startup never reached cleanup")
	}
	session, err := f.h.taskRepo.GetTaskSession(t.Context(), run.SessionID)
	require.NoError(t, err)
	require.NotEqual(t, models.TaskSessionStateFailed, session.State,
		"shutdown cancellation must not project a startup failure")
	require.NotEqual(t, models.TaskSessionStateCancelled, session.State,
		"shutdown cancellation must not terminalize the session")
	_, hasError := models.LoadLastAgentError(session.Metadata)
	require.False(t, hasError, "shutdown cancellation must not add an agent error")
	task, err := f.h.taskRepo.GetTask(t.Context(), run.TaskID)
	require.NoError(t, err)
	require.NotEqual(t, v1.TaskStateFailed, task.State,
		"shutdown cancellation must not fail the task")

	recoveryResult := make(chan error, 1)
	go func() {
		_, recoverErr := recovered.RecoverSession(context.Background(), run.TaskID, run.SessionID, "resume")
		recoveryResult <- recoverErr
	}()
	select {
	case <-launchEntered:
	case <-time.After(10 * time.Second):
		t.Fatal("replacement resume never reached launch registration")
	}
	// The replacement now holds a new start attempt. Finish the retired
	// launch's cleanup before registration continues.
	releaseOldStop()
	select {
	case <-stopFinished:
	case <-time.After(10 * time.Second):
		t.Fatal("retired startup cleanup never finished")
	}
	releaseReplacement()
	select {
	case recoverErr := <-recoveryResult:
		require.NoError(t, recoverErr)
	case <-time.After(10 * time.Second):
		t.Fatal("replacement resume did not finish")
	}
	require.Eventually(t, func() bool {
		current, getErr := f.h.taskRepo.GetTaskSession(t.Context(), run.SessionID)
		if getErr != nil {
			return false
		}
		return current.State == models.TaskSessionStateWaitingForInput
	}, 10*time.Second, 20*time.Millisecond, "replacement must reach WAITING_FOR_INPUT on the same session")
	require.Equal(t, 2, f.backend.CreateCount(), "replacement registered the same session once")
	session, err = f.h.taskRepo.GetTaskSession(t.Context(), run.SessionID)
	require.NoError(t, err)
	t.Logf("replacement session state after recovery: %s", session.State)
	require.Equal(t, run.SessionID, session.ID)
	_, hasError = models.LoadLastAgentError(session.Metadata)
	require.False(t, hasError, "successor must not inherit the interrupted launch's failure")
}
