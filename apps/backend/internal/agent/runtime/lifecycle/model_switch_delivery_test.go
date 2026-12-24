package lifecycle

import (
	"context"
	"errors"
	"testing"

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
		name        string
		attachments []MessageAttachment
		wantCurrent bool
	}{
		{name: "attachment-only reuse", attachments: []MessageAttachment{current}, wantCurrent: true},
		{name: "passive resume"},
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
				StartAgent: true, PreviousExecutionID: "previous-execution", Attachments: test.attachments,
			}
			require.NoError(t, execution.bindLaunchPromptInput(request))
			prompt, attachments, input := execution.acpStartupInput()
			require.Empty(t, prompt, "attachment-only startup must not restore stale text")
			if test.wantCurrent {
				require.Equal(t, []MessageAttachment{current}, attachments)
				require.NotNil(t, input)
				require.NotContains(t, execution.MetadataSnapshot(), "attachments")
				return
			}
			require.Empty(t, attachments, "passive resume cannot replay stale launch attachments")
			require.Nil(t, input)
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
	beforeAdmission, onDispatched, onFailure := execution.takeInitialPromptDispatchCallbacks()
	require.NotNil(t, beforeAdmission)
	require.NotNil(t, onDispatched)
	require.NotNil(t, onFailure)

	successor := &initialPromptInput{attemptID: "successor-attempt", taskDescription: "successor switch"}
	execution.initialPromptInput.Store(successor)
	require.ErrorIs(t, beforeAdmission(context.Background(), "first switch", nil), ErrInitialPromptInputSuperseded)
	onDispatched()
	onFailure()
	require.False(t, accepted, "a stale callback cannot settle a successor's delivery")
	require.False(t, failed, "a stale callback cannot fail a successor's delivery")
	require.Same(t, successor, execution.initialPromptInput.Load())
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
