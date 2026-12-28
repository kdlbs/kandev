package handlers

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
)

const resumedPrompt = "resumed"

// bootMessage stores startup output the way a resumed agent does, in its own
// completed lifecycle-only turn.
func (f *selfStartedFixture) bootMessage(t *testing.T) {
	t.Helper()
	message, err := f.svc.CreateMessage(t.Context(), &service.CreateMessageRequest{
		TaskSessionID: "session", TaskID: "task", Content: "agent started", AuthorType: "agent",
		Type: string(models.MessageTypeScriptExecution), CompletedTurn: true,
	})
	require.NoError(t, err)
	turn, err := f.repo.GetTurn(t.Context(), message.TurnID)
	require.NoError(t, err)
	require.Equal(t, true, turn.Metadata[models.TurnMetaKeyLifecycleOnly])
}

func (f *selfStartedFixture) resume(t *testing.T) {
	t.Helper()
	createStepCompleteRecoveryTurn(t, f.repo, resumedPrompt, "task", "session")
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestResumedOwnerLifecycleTurn(t *testing.T) {
	for name, open := range map[string]func(*testing.T, *selfStartedFixture) (invocation, source string){
		"after prompt": func(t *testing.T, f *selfStartedFixture) (string, string) {
			f.resume(t)
			f.bootMessage(t)
			return resumedPrompt, resumedPrompt
		},
		"before prompt": func(t *testing.T, f *selfStartedFixture) (string, string) {
			f.bootMessage(t)
			f.resume(t)
			return resumedPrompt, resumedPrompt
		},
		"after self-started turn": func(t *testing.T, f *selfStartedFixture) (string, string) {
			current := f.wake(t, "text")
			f.bootMessage(t)
			return selfStartedPrompt, current
		},
	} {
		t.Run(name+"/signal", func(t *testing.T) {
			f := newSelfStartedFixture(t)
			invocation, source := open(t, f)
			payload := f.signal(t, "session", invocation)
			require.Equal(t, true, payload["accepted"], "response: %v", payload)
			session, err := f.repo.GetTaskSession(t.Context(), "session")
			require.NoError(t, err)
			signal, ok := models.LoadPendingStepSignal(session.Metadata)
			require.True(t, ok)
			require.Equal(t, source, signal.SourceTurnID)

			f.bootMessage(t)
			require.Equal(t, "already_signaled", f.signal(t, "session", invocation)["reason"])
		})
		t.Run(name+"/wait", func(t *testing.T) {
			f := newSelfStartedFixture(t)
			invocation, source := open(t, f)
			payload := f.wait(t, "session", invocation)
			require.Equal(t, "registered", payload["status"], "response: %v", payload)
			wait, err := f.repo.GetWorkflowWait(t.Context(), "task", workflowWaitIDForSession(t, f.repo, "session"))
			require.NoError(t, err)
			require.Equal(t, source, wait.YieldTurnID)
		})
	}
	t.Run("without an invocation", func(t *testing.T) {
		f := newSelfStartedFixture(t)
		f.resume(t)
		f.bootMessage(t)
		launch, err := f.handlers.stepCompletionLaunchStep(t.Context(), "session", "step-a", "")
		require.NoError(t, err)
		require.Equal(t, resumedPrompt, launch.TurnID)
	})
}

// @covers AC-TASKS-STEP-AUTHORITY-001.2
func TestResumedOwnerLifecycleTurnRefusals(t *testing.T) {
	f := newSelfStartedFixture(t)
	f.resume(t)
	f.bootMessage(t)
	require.Equal(t, ws.ErrorCodeValidation, f.signal(t, "session", selfStartedPrompt)["code"])
	require.Equal(t, "stale", f.wait(t, "session", selfStartedPrompt)["status"])
	f.requireUntouched(t)
}
