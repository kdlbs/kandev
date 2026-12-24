package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/events"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.18
// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.19
func TestModelSwitchDeliveryResume(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-switch", SessionID: "session-switch", isResumedSession: true,
		metadata: map[string]interface{}{
			"task_description": "old prompt",
			"attachments":      []MessageAttachment{{AttachmentID: "old-file", Type: "resource", Name: "old.txt"}},
		},
	}
	require.NoError(t, manager.executionStore.Add(execution))
	first := &LaunchRequest{
		ModelSwitchInput:     true,
		ModelSwitchAttemptID: "first-attempt",
		TaskDescription:      "continue with the same text",
		Attachments: []MessageAttachment{{
			AttachmentID: "first-file", Type: "resource", Name: "first.txt", DeliveryMode: "path",
		}},
	}
	require.NoError(t, execution.bindLaunchPromptInput(first))
	require.NotContains(t, execution.MetadataSnapshot(), "task_description")
	require.NotContains(t, execution.MetadataSnapshot(), "attachments")

	for attempt := 0; attempt < 2; attempt++ {
		prompt, attachments, input := execution.acpStartupInput()
		require.Equal(t, first.TaskDescription, prompt)
		require.Equal(t, first.Attachments, attachments)
		require.NotNil(t, input, "a pre-dispatch retry retains the same transient input")
	}

	var firstAccepted bool
	require.NoError(t, manager.RegisterInitialPromptDispatchCallbacks(
		execution.ID, func() { firstAccepted = true }, nil,
	))
	_, staleDispatch, _ := execution.takeInitialPromptDispatchCallbacks()

	second := &LaunchRequest{
		ModelSwitchInput:     true,
		ModelSwitchAttemptID: "second-attempt",
		TaskDescription:      first.TaskDescription,
		Attachments: []MessageAttachment{{
			AttachmentID: "second-file", Type: "resource", Name: "second.txt", DeliveryMode: "path",
		}},
	}
	require.NotNil(t, staleDispatch)
	staleDispatch()
	require.True(t, firstAccepted)
	require.Nil(t, execution.initialPromptInput.Load())
	require.NoError(t, execution.bindLaunchPromptInput(second))
	staleDispatch()
	prompt, attachments, input := execution.acpStartupInput()
	require.Equal(t, second.TaskDescription, prompt)
	require.Equal(t, second.Attachments, attachments)
	require.NotNil(t, input, "a stale callback cannot retire a successor with identical text")

	var secondAccepted bool
	require.NoError(t, manager.RegisterInitialPromptDispatchCallbacks(
		execution.ID, func() { secondAccepted = true }, nil,
	))
	_, currentDispatch, _ := execution.takeInitialPromptDispatchCallbacks()
	require.NotNil(t, currentDispatch)
	currentDispatch()
	require.True(t, secondAccepted)
	require.Nil(t, execution.initialPromptInput.Load())

	prompt, attachments, input = execution.acpStartupInput()
	require.Empty(t, prompt, "ordinary resume does not replay accepted switch text")
	require.Empty(t, attachments, "switch descriptors never enter replayable launch metadata")
	require.Nil(t, input)

	ordinaryResume := &AgentExecution{
		isResumedSession: true,
		metadata: map[string]interface{}{
			"task_description": "old prompt",
			"attachments":      []MessageAttachment{{AttachmentID: "old-file", Type: "resource", Name: "old.txt"}},
		},
	}
	require.NoError(t, ordinaryResume.bindLaunchPromptInput(&LaunchRequest{}))
	prompt, attachments, input = ordinaryResume.acpStartupInput()
	require.Empty(t, prompt)
	require.Empty(t, attachments, "ordinary resume cannot replay attachments from prior launch metadata")
	require.Nil(t, input)

	officePrompt := "continue the scheduled wake"
	officeWake := &AgentExecution{
		isResumedSession: true,
		metadata: map[string]interface{}{
			"attachments": []MessageAttachment{{AttachmentID: "wake-file", Type: "resource", Name: "wake.txt"}},
		},
	}
	officeWake.officeWakePrompt.Store(&officePrompt)
	prompt, attachments, input = officeWake.acpStartupInput()
	require.Equal(t, officePrompt, prompt)
	require.Equal(t, []MessageAttachment{{AttachmentID: "wake-file", Type: "resource", Name: "wake.txt"}}, attachments)
	require.Nil(t, input)
}

func TestRetainedRuntimeReuseUsesCurrentAttachmentsOnly(t *testing.T) {
	current := MessageAttachment{AttachmentID: "current-file", Type: "resource", Name: "current.txt", DeliveryMode: "path"}
	for _, test := range []struct {
		name                        string
		taskDescription             string
		deliverySubmissionID        string
		forceContextContinuation    bool
		attachments                 []MessageAttachment
		wantPrompt                  string
		wantAttachments             []MessageAttachment
		wantInitialPromptInputBound bool
	}{
		{
			name: "attachment-only reuse", taskDescription: "stale task description",
			attachments: []MessageAttachment{current}, wantAttachments: []MessageAttachment{current},
			wantInitialPromptInputBound: true,
		},
		{name: "passive resume", taskDescription: "stale task description"},
		{
			name: "submitted text-only reuse", taskDescription: "current submitted message",
			deliverySubmissionID: "current-submission", wantPrompt: "current submitted message",
			wantInitialPromptInputBound: true,
		},
		{
			name: "submitted message with attachments", taskDescription: "current submitted message",
			deliverySubmissionID: "current-submission", attachments: []MessageAttachment{current},
			wantPrompt: "current submitted message", wantAttachments: []MessageAttachment{current},
			wantInitialPromptInputBound: true,
		},
		{
			name: "context continuation", taskDescription: "current continuation prompt",
			forceContextContinuation: true, wantPrompt: "current continuation prompt",
			wantInitialPromptInputBound: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			execution := &AgentExecution{
				isResumedSession: true,
				metadata: map[string]interface{}{
					"task_description": "stale prompt",
					"attachments": []MessageAttachment{{
						AttachmentID: "stale-file", Type: "resource", Name: "stale.txt",
					}},
				},
			}
			request := &LaunchRequest{
				StartAgent: true, PreviousExecutionID: "previous-execution",
				TaskDescription: test.taskDescription, InitialDeliverySubmissionID: test.deliverySubmissionID,
				ForceContextContinuation: test.forceContextContinuation, Attachments: test.attachments,
			}
			require.NoError(t, execution.bindLaunchPromptInput(request))
			prompt, attachments, input := execution.acpStartupInput()
			require.Equal(t, test.wantPrompt, prompt)
			require.Equal(t, test.wantAttachments, attachments)
			require.Equal(t, test.wantInitialPromptInputBound, input != nil)
			if test.wantInitialPromptInputBound {
				require.NotContains(t, execution.MetadataSnapshot(), "attachments")
			}
		})
	}
}

func TestModelSwitchDeliveryFailureUsesCurrentInitialPromptReservation(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{
		ID: "execution-switch-failure", TaskID: "task-switch-failure", SessionID: "session-switch-failure",
		Status: v1.AgentStatusStarting, acpSessionID: "provider-session-switch", sessionInitialized: true,
	}
	execution.beginStartupAttempt()
	require.NoError(t, manager.executionStore.Add(execution))
	reservation := execution.reserveInitialPrompt()

	manager.handleInitialPromptFailure(InitialPromptFailure{
		ExecutionID: execution.ID, SessionID: execution.SessionID,
		InitialPromptReservation: reservation, Err: errors.New("attachment storage unavailable"),
	})

	require.Equal(t, v1.AgentStatusFailed, execution.Status)
	require.Equal(t, "attachment storage unavailable", execution.ErrorMessage)
}

func TestModelSwitchDeliveryCannotReattachWithoutDispatch(t *testing.T) {
	manager := newTestManager(t)
	server := newMockAgentServer(t)
	t.Cleanup(server.Close)
	execution := &AgentExecution{
		ID: "execution-switch-reattach", TaskID: "task-switch-reattach", SessionID: "session-switch-reattach",
		AgentProfileID: "profile-switch-reattach", startupDisposition: AgentStartupReattachedExisting,
		agentctl: createTestClient(t, server.server.URL),
	}
	defer execution.agentctl.Close()
	require.NoError(t, execution.bindLaunchPromptInput(&LaunchRequest{
		ModelSwitchInput: true, ModelSwitchAttemptID: "reattach-attempt", TaskDescription: "pending switch input",
	}))
	require.NoError(t, manager.executionStore.Add(execution))

	err := manager.StartAgentProcess(context.Background(), execution.ID)
	require.ErrorContains(t, err, "initial prompt cannot be delivered while reattaching")
	require.NotNil(t, execution.initialPromptInput.Load(), "failed reattachment must keep input available for recovery")
}

func TestModelSwitchDeliveryPromotionDoesNotRetainAcceptedInput(t *testing.T) {
	tests := []struct {
		name                string
		previousExecutionID string
	}{
		{name: "first startup"},
		{name: "replacement startup", previousExecutionID: "previous-execution"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := newTestManager(t)
			manager.profileResolver = &countingProfileResolver{info: &AgentProfileInfo{
				ProfileID: "profile-switch-promotion", AgentName: "auggie",
			}}
			execution := &AgentExecution{
				ID: "workspace-only-switch", SessionID: "session-switch-promotion",
				TaskID: "task-switch-promotion", AgentProfileID: "profile-switch-promotion",
			}
			require.NoError(t, manager.executionStore.Add(execution))
			request := &LaunchRequest{
				TaskID: execution.TaskID, SessionID: execution.SessionID,
				AgentProfileID:      execution.AgentProfileID,
				PreviousExecutionID: test.previousExecutionID,
				ModelSwitchInput:    true, TaskDescription: "the current switch message",
				Attachments: []MessageAttachment{{AttachmentID: "current-file", Type: "resource", Name: "current.txt"}},
			}

			promoted, err := manager.Launch(context.Background(), request)
			require.NoError(t, err)
			require.Same(t, execution, promoted)
			require.NotEmpty(t, request.ModelSwitchAttemptID)
			require.NotContains(t, promoted.MetadataSnapshot(), "task_description")
			require.NotContains(t, promoted.MetadataSnapshot(), "attachments")

			accepted := false
			require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacksForAttempt(
				promoted.ID, request.ModelSwitchAttemptID, nil, func() { accepted = true }, nil,
			))
			_, onDispatched, _ := promoted.takeInitialPromptDispatchCallbacks()
			require.NotNil(t, onDispatched)
			onDispatched()
			require.True(t, accepted)

			prompt, attachments, input := promoted.acpStartupInput()
			require.Empty(t, prompt)
			require.Empty(t, attachments)
			require.Nil(t, input)
		})
	}
}

func TestModelSwitchDeliveryRejectsCoalescedDifferentAttempt(t *testing.T) {
	execution := &AgentExecution{
		ID: "workspace-only-coalesced", SessionID: "session-switch-coalesced",
		TaskID: "task-switch-coalesced", AgentProfileID: "profile-switch-coalesced",
	}
	firstRequest := &LaunchRequest{
		TaskID: execution.TaskID, SessionID: execution.SessionID, AgentProfileID: execution.AgentProfileID,
		ModelSwitchInput: true, ModelSwitchAttemptID: "first-attempt", TaskDescription: "first switch attempt",
	}
	secondRequest := &LaunchRequest{
		TaskID: execution.TaskID, SessionID: execution.SessionID, AgentProfileID: execution.AgentProfileID,
		ModelSwitchInput: true, ModelSwitchAttemptID: "second-attempt", TaskDescription: "second switch attempt",
	}
	require.NoError(t, execution.bindLaunchPromptInput(firstRequest))
	require.ErrorIs(t, execution.bindLaunchPromptInput(secondRequest), ErrInitialPromptInputSuperseded)
	require.ErrorIs(t, validateLaunchInitialPromptInput(execution, secondRequest), ErrInitialPromptInputSuperseded)
	input := execution.initialPromptInput.Load()
	require.NotNil(t, input)
	require.Equal(t, firstRequest.TaskDescription, input.taskDescription)
}

func TestModelSwitchDeliveryAttemptOwnsInitialCallbacks(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{ID: "execution-callback-owner", SessionID: "session-callback-owner"}
	first := &initialPromptInput{attemptID: "first-attempt", taskDescription: "first switch"}
	execution.initialPromptInput.Store(first)
	require.NoError(t, manager.executionStore.Add(execution))
	var accepted, failed bool
	require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacksForAttempt(
		execution.ID, first.attemptID,
		func(context.Context, string, []v1.MessageAttachment) error { return nil },
		func() { accepted = true }, func() { failed = true },
	))
	beforeAdmission, onDispatched, onFailure, matched := execution.takeInitialPromptDispatchCallbacksForInput(first)
	require.True(t, matched)
	require.NotNil(t, beforeAdmission)
	require.NotNil(t, onDispatched)
	require.NotNil(t, onFailure)

	const successorAttempt = "successor-attempt"
	successor := &initialPromptInput{attemptID: successorAttempt, taskDescription: "successor switch"}
	execution.initialPromptInput.Store(successor)
	var successorAccepted, successorFailed bool
	require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacksForAttempt(
		execution.ID, successorAttempt, nil,
		func() { successorAccepted = true }, func() { successorFailed = true },
	))
	require.ErrorIs(t, beforeAdmission(context.Background(), "first switch", nil), ErrInitialPromptInputSuperseded)
	onDispatched()
	onFailure()
	require.False(t, accepted, "a stale callback cannot settle a successor's delivery")
	require.False(t, failed, "a stale callback cannot fail a successor's delivery")
	require.Same(t, successor, execution.initialPromptInput.Load())
	_, _, _, matched = execution.takeInitialPromptDispatchCallbacksForInput(first)
	require.False(t, matched, "a stale startup failure cannot take successor callbacks")
	_, successorDispatch, successorFailure, matched := execution.takeInitialPromptDispatchCallbacksForInput(successor)
	require.True(t, matched)
	require.NotNil(t, successorDispatch)
	require.NotNil(t, successorFailure)
	successorDispatch()
	require.True(t, successorAccepted)
	require.False(t, successorFailed)
	require.ErrorIs(t, manager.RegisterInitialPromptAdmissionCallbacksForAttempt(
		execution.ID, first.attemptID, nil, nil, nil,
	), ErrInitialPromptInputSuperseded)
}

func TestModelSwitchDeliveryPassthroughUsesTransientInput(t *testing.T) {
	manager, _, execution := newPassthroughRunnerManager(t)
	execution.isResumedSession = true
	request := &LaunchRequest{
		ModelSwitchInput: true, ModelSwitchAttemptID: "passthrough-attempt",
		TaskDescription: "continue with the replacement model",
		Attachments: []MessageAttachment{{
			Type: "resource", Data: "bm90ZXM=", Name: "notes.txt", DeliveryMode: "path",
		}},
	}
	require.NoError(t, execution.bindLaunchPromptInput(request))

	_, passthroughConfig, _, command, _, err := manager.passthroughAgentCommandWithPreparation(
		context.Background(), execution, nil, nil,
	)
	require.NoError(t, err)
	require.Same(t, execution.initialPromptInput.Load(), command.startupInput)
	require.Contains(t, command.initialPrompt, request.TaskDescription)
	require.Contains(t, command.initialPrompt, "notes.txt")
	require.True(t, requiresPassthroughInitialPrompt(execution, passthroughConfig))

	execution.PassthroughProcessID = "proc-switch"
	execution.passthroughInitialPromptProcessID = execution.PassthroughProcessID
	runner := &fakePassthroughRunner{}
	manager.autoInjectInitialPromptWithInput(
		runner, execution, passthroughConfig, execution.PassthroughProcessID, command.startupInput, command.initialPrompt,
	)
	require.Nil(t, execution.initialPromptInput.Load(), "accepted passthrough input is retired after writing")
}

// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.18
// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.19
func TestModelSwitchDeliveryPassthroughAdmission(t *testing.T) {
	tests := []struct {
		name         string
		refuse       bool
		waitErr      error
		writeErr     error
		wantAdmitted int
		wantWrites   int
		wantAccepted int
		wantFailed   int
	}{
		{name: "refused", refuse: true, wantAdmitted: 1, wantFailed: 1},
		{name: "accepted", wantAdmitted: 1, wantWrites: 2, wantAccepted: 1},
		{name: "write failed", writeErr: errors.New("runner disconnected"), wantAdmitted: 1, wantWrites: 1, wantFailed: 1},
		{name: "readiness timed out", waitErr: context.DeadlineExceeded, wantFailed: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager, _, execution := newPassthroughRunnerManager(t)
			eventBus := &MockEventBusWithTracking{}
			manager.eventPublisher = NewEventPublisher(eventBus, newTestRegistryLogger())
			execution.isResumedSession = true
			if test.writeErr != nil {
				execution.beginStartupAttempt()
			}
			request := &LaunchRequest{
				ModelSwitchInput: true, ModelSwitchAttemptID: "passthrough-admission-attempt",
				TaskDescription: "continue with the replacement model",
				Attachments: []MessageAttachment{{
					Type: "resource", Data: "bm90ZXM=", Name: "notes.txt", DeliveryMode: "prompt",
				}},
			}
			require.NoError(t, execution.bindLaunchPromptInput(request))
			_, passthroughConfig, _, command, _, err := manager.passthroughAgentCommandWithPreparation(
				context.Background(), execution, nil, nil,
			)
			require.NoError(t, err)

			execution.PassthroughProcessID = "proc-switch-admission"
			execution.passthroughInitialPromptProcessID = execution.PassthroughProcessID
			runner := &fakePassthroughRunner{waitErr: test.waitErr, writeErr: test.writeErr}
			admitted, accepted, failed := 0, 0, 0
			require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacksForAttempt(
				execution.ID, request.ModelSwitchAttemptID,
				func(_ context.Context, prompt string, attachments []v1.MessageAttachment) error {
					admitted++
					require.Contains(t, prompt, request.TaskDescription)
					require.Equal(t, convertAttachments(request.Attachments), attachments)
					if test.refuse {
						return context.Canceled
					}
					return nil
				},
				func() { accepted++ }, func() { failed++ },
			))

			manager.autoInjectInitialPromptWithInput(
				runner, execution, passthroughConfig, execution.PassthroughProcessID,
				command.startupInput, command.initialPrompt,
			)

			require.Equal(t, test.wantAdmitted, admitted)
			require.Equal(t, test.wantAccepted, accepted)
			require.Equal(t, test.wantFailed, failed)
			require.Len(t, runner.writes, test.wantWrites)
			if test.refuse {
				require.False(t, runner.writeCalled, "refused admission must not write prompt bytes")
			}
			if test.wantAccepted == 1 {
				require.Nil(t, execution.initialPromptInput.Load(), "accepted input is retired")
			} else {
				require.NotNil(t, execution.initialPromptInput.Load(), "failed input remains available for an explicit retry")
			}
			if test.writeErr != nil || test.waitErr != nil {
				require.Equal(t, v1.AgentStatusFailed, execution.Status)
				wantError := test.writeErr
				if wantError == nil {
					wantError = test.waitErr
				}
				require.Contains(t, execution.ErrorMessage, wantError.Error())
				require.Contains(t, publishedSubjects(eventBus), events.AgentFailed)
			}
		})
	}
}

func TestModelSwitchDeliveryPassthroughLegacyPromptSkipsDurableAdmission(t *testing.T) {
	manager, _, execution := newPassthroughRunnerManager(t)
	execution.setMetadataValue("task_description", "legacy passthrough prompt")
	execution.PassthroughProcessID = "legacy-process"
	execution.passthroughInitialPromptProcessID = execution.PassthroughProcessID
	runner := &fakePassthroughRunner{}
	var admitted, accepted, failed int
	require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacks(
		execution.ID,
		func(context.Context, string, []v1.MessageAttachment) error {
			admitted++
			return nil
		},
		func() { accepted++ },
		func() { failed++ },
	))

	manager.autoInjectInitialPromptWithInput(
		runner, execution, agents.PassthroughConfig{SubmitSequence: "\r"}, execution.PassthroughProcessID, nil,
	)

	require.Equal(t, []string{"legacy passthrough prompt\r"}, runner.writes)
	require.Zero(t, admitted, "legacy metadata prompts do not create an unresolved ACP submission")
	require.Equal(t, 1, accepted)
	require.Zero(t, failed)
}

func TestModelSwitchDeliveryPassthroughLegacyPromptFlagSkipsDurableAdmission(t *testing.T) {
	manager, _, execution := newPassthroughRunnerManager(t)
	var admitted int
	var accepted, failed int
	require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacks(
		execution.ID,
		func(context.Context, string, []v1.MessageAttachment) error {
			admitted++
			return nil
		}, func() { accepted++ }, func() { failed++ },
	))

	onDispatched, onFailure, err := manager.admitPassthroughPromptFlag(
		context.Background(), execution,
		passthroughCommand{initialPrompt: "legacy passthrough prompt"},
	)

	require.NoError(t, err)
	require.Zero(t, admitted, "legacy metadata prompts do not create an unresolved ACP submission")
	require.NotNil(t, onDispatched)
	require.NotNil(t, onFailure)
	onDispatched()
	require.Equal(t, 1, accepted)
	require.Zero(t, failed)
}

type replacedPassthroughRunner struct {
	execution *AgentExecution
	writes    int
}

func (r *replacedPassthroughRunner) WaitForFirstIdle(context.Context, string) error { return nil }

func (r *replacedPassthroughRunner) WriteStdin(processID, _ string) error {
	r.writes++
	if r.writes == 1 {
		r.execution.passthroughLifecycleMu.Lock()
		r.execution.PassthroughProcessID = "replacement-process"
		r.execution.passthroughLifecycleMu.Unlock()
		return nil
	}
	return errors.New("old PTY closed")
}

// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.18
// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.19
func TestModelSwitchDeliveryPassthroughLateWriteDoesNotFailReplacement(t *testing.T) {
	manager, _, execution := newPassthroughRunnerManager(t)
	eventBus := &MockEventBusWithTracking{}
	manager.eventPublisher = NewEventPublisher(eventBus, newTestRegistryLogger())
	execution.isResumedSession = true
	request := &LaunchRequest{
		ModelSwitchInput: true, ModelSwitchAttemptID: "late-write-attempt", TaskDescription: "switch message",
	}
	require.NoError(t, execution.bindLaunchPromptInput(request))
	_, passthroughConfig, _, command, _, err := manager.passthroughAgentCommandWithPreparation(
		context.Background(), execution, nil, nil,
	)
	require.NoError(t, err)
	execution.PassthroughProcessID = "original-process"
	execution.passthroughInitialPromptProcessID = execution.PassthroughProcessID
	runner := &replacedPassthroughRunner{execution: execution}

	failureCalls := 0
	require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacksForAttempt(
		execution.ID, request.ModelSwitchAttemptID, nil, nil, func() { failureCalls++ },
	))
	manager.autoInjectInitialPromptWithInput(
		runner, execution, passthroughConfig, "original-process", command.startupInput, command.initialPrompt,
	)

	require.Equal(t, "replacement-process", execution.PassthroughProcessID)
	require.Equal(t, v1.AgentStatusRunning, execution.Status)
	require.Empty(t, execution.ErrorMessage)
	require.Equal(t, 1, failureCalls)
	require.NotNil(t, execution.initialPromptInput.Load(), "failed delivery remains available for explicit retry")
	require.NotContains(t, publishedSubjects(eventBus), events.AgentFailed)
}

// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.18
// @covers AC-TASKS-PROMPT-ATTACHMENTS-001.19
func TestModelSwitchDeliveryPassthroughPromptFlagAdmission(t *testing.T) {
	tests := []struct {
		name   string
		refuse bool
	}{
		{name: "refused", refuse: true},
		{name: "accepted"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager, runner, execution := newPassthroughRunnerManager(t)
			const agentID = "model-switch-prompt-flag-agent"
			require.NoError(t, manager.registry.Register(&testAgent{
				id: agentID, enabled: true,
				StandardPassthrough: agents.StandardPassthrough{Cfg: agents.PassthroughConfig{
					Supported: true, PassthroughCmd: agents.NewCommand("sh", "-c", "sleep 30"),
					PromptFlag: agents.NewParam("--prompt", "{prompt}"), SubmitSequence: "\r",
				}},
			}))
			manager.profileResolver = &mockPassthroughProfileResolver{agentName: agentID, cliPassthrough: true}
			execution.AgentID = agentID
			execution.Status = v1.AgentStatusRunning
			request := &LaunchRequest{
				ModelSwitchInput: true, ModelSwitchAttemptID: "prompt-flag-attempt",
				TaskDescription: "continue with the replacement model",
			}
			require.NoError(t, execution.bindLaunchPromptInput(request))

			admitted, accepted, failed := 0, 0, 0
			require.NoError(t, manager.RegisterInitialPromptAdmissionCallbacksForAttempt(
				execution.ID, request.ModelSwitchAttemptID,
				func(context.Context, string, []v1.MessageAttachment) error {
					admitted++
					if test.refuse {
						return context.Canceled
					}
					return nil
				},
				func() { accepted++ }, func() { failed++ },
			))

			err := manager.startPassthroughSession(context.Background(), execution, nil)
			if execution.PassthroughProcessID != "" {
				t.Cleanup(func() { _ = runner.Stop(context.Background(), execution.PassthroughProcessID) })
			}
			if test.refuse {
				require.ErrorIs(t, err, context.Canceled)
				require.Empty(t, execution.PassthroughProcessID, "refused admission must not start a process with the prompt flag")
				require.Equal(t, 0, accepted)
				require.Equal(t, 1, failed)
				return
			}
			require.NoError(t, err)
			require.NotEmpty(t, execution.PassthroughProcessID)
			require.Equal(t, 1, admitted)
			require.Equal(t, 1, accepted)
			require.Zero(t, failed)
			require.Nil(t, execution.initialPromptInput.Load(), "accepted input is retired")
		})
	}
}

func TestModelSwitchDeliveryPassthroughResumeIgnoresStaleInput(t *testing.T) {
	manager, _, execution := newPassthroughRunnerManager(t)
	execution.isResumedSession = true
	execution.setMetadataValue("task_description", "old passthrough prompt")
	execution.setMetadataValue("attachments", []MessageAttachment{{
		Type: "resource", Data: "c3RhbGU=", Name: "old.txt", DeliveryMode: "path",
	}})

	_, _, _, command, _, err := manager.passthroughAgentCommandWithPreparation(
		context.Background(), execution, nil, nil,
	)
	require.NoError(t, err)
	require.Empty(t, command.initialPrompt)
}
