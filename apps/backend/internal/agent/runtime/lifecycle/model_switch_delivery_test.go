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
		ModelSwitchInput: true,
		TaskDescription:  "continue with the same text",
		Attachments: []MessageAttachment{{
			AttachmentID: "first-file", Type: "resource", Name: "first.txt", DeliveryMode: "path",
		}},
	}
	execution.bindLaunchPromptInput(first)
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
		ModelSwitchInput: true,
		TaskDescription:  first.TaskDescription,
		Attachments: []MessageAttachment{{
			AttachmentID: "second-file", Type: "resource", Name: "second.txt", DeliveryMode: "path",
		}},
	}
	execution.bindLaunchPromptInput(second)
	require.NotNil(t, staleDispatch)
	staleDispatch()
	require.True(t, firstAccepted)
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
	require.Nil(t, execution.modelSwitchPromptInput.Load())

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
	ordinaryResume.bindLaunchPromptInput(&LaunchRequest{})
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
	execution.bindLaunchPromptInput(&LaunchRequest{ModelSwitchInput: true, TaskDescription: "pending switch input"})
	require.NoError(t, manager.executionStore.Add(execution))

	err := manager.StartAgentProcess(context.Background(), execution.ID)
	require.ErrorContains(t, err, "model-switch prompt cannot be delivered while reattaching")
	require.NotNil(t, execution.modelSwitchPromptInput.Load(), "failed reattachment must keep input available for recovery")
}
