package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type wakeupResumeFixture struct {
	svc  *Service
	repo interface {
		GetTaskSession(context.Context, string) (*models.TaskSession, error)
		SetSessionMetadataKey(context.Context, string, string, any) error
	}
	agent    *mockAgentManager
	messages *mockMessageCreator
	hold     *models.WakeupHold
}

type wakeupResumeMessageReaderFixture struct {
	*mockMessageCreator
	sessionID string
	revision  string
}

func (r *wakeupResumeMessageReaderFixture) GetSessionMessage(
	_ context.Context,
	messageID string,
) (*models.Message, error) {
	if messageID != wakeupResumeMessageID(r.sessionID, r.revision) {
		return nil, nil
	}
	r.mockMessageCreator.mu.Lock()
	defer r.mockMessageCreator.mu.Unlock()
	for _, message := range r.mockMessageCreator.userMessages {
		if message.sessionID == r.sessionID &&
			message.metadata["wakeup_hold_revision"] == r.revision {
			return &models.Message{
				ID: messageID, TaskSessionID: r.sessionID, AuthorType: models.MessageAuthorUser,
				Metadata: message.metadata,
			}, nil
		}
	}
	return nil, nil
}

func newWakeupResumeFixture(t *testing.T) *wakeupResumeFixture {
	t.Helper()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-wakeup-resume", "session-wakeup-resume", models.TaskSessionStateWaitingForInput)
	agent := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), agent)
	svc.executor = withTestCapabilities(executor.NewExecutor(agent, repo, testLogger(), executor.ExecutorConfig{}))
	svc.turnService = &repoBackedTurnService{repo: repo}
	messages := &mockMessageCreator{}
	svc.messageCreator = &wakeupResumeMessageReaderFixture{
		mockMessageCreator: messages, sessionID: "session-wakeup-resume",
		revision: "blocked-wakeup-revision",
	}
	session, err := repo.GetTaskSession(context.Background(), "session-wakeup-resume")
	require.NoError(t, err)
	session.AgentExecutionID = "execution-wakeup-resume"
	require.NoError(t, repo.UpdateTaskSession(context.Background(), session))
	seedExecutorRunning(t, repo, session.ID, session.TaskID, session.AgentExecutionID)
	hold := &models.WakeupHold{
		Revision: "blocked-wakeup-revision",
		State:    models.WakeupHoldStateBlocked,
		Blocked: &models.BlockedWakeupInfo{
			Title:          "scripts/pr-await 6171",
			ExitCode:       intPointer(0),
			FirstToolTitle: "Read PR checks",
			Resumable:      true,
		},
	}
	require.NoError(t, repo.SetSessionMetadataKey(
		context.Background(), session.ID, models.SessionMetaKeyWakeupHold, hold,
	))
	return &wakeupResumeFixture{svc: svc, repo: repo, agent: agent, messages: messages, hold: hold}
}

func intPointer(value int) *int { return &value }

func (f *wakeupResumeFixture) persistedHold(t *testing.T) *models.WakeupHold {
	t.Helper()
	session, err := f.repo.GetTaskSession(context.Background(), "session-wakeup-resume")
	require.NoError(t, err)
	raw := session.Metadata[models.SessionMetaKeyWakeupHold]
	if raw == nil {
		return nil
	}
	switch hold := raw.(type) {
	case *models.WakeupHold:
		return hold
	case map[string]interface{}:
		encoded, marshalErr := json.Marshal(hold)
		require.NoError(t, marshalErr)
		var decoded models.WakeupHold
		require.NoError(t, json.Unmarshal(encoded, &decoded))
		return &decoded
	default:
		t.Fatalf("unexpected wakeup hold value %T", raw)
		return nil
	}
}

func TestWakeupHoldResumeClaimsOneVisiblePrompt(t *testing.T) {
	fixture := newWakeupResumeFixture(t)
	require.False(t, fixture.persistedHold(t).ResumeRequested)
	promptEntered := make(chan struct{})
	releasePrompt := make(chan struct{})
	fixture.agent.promptAgentFunc = func(
		_ context.Context, _, _ string, _ []v1.MessageAttachment, _ bool,
	) (*executor.PromptResult, error) {
		close(promptEntered)
		<-releasePrompt
		return &executor.PromptResult{}, nil
	}
	firstResult := make(chan error, 1)
	go func() {
		firstResult <- fixture.svc.ResumeBlockedWakeup(
			context.Background(), "session-wakeup-resume", fixture.hold.Revision,
		)
	}()

	select {
	case <-promptEntered:
	case <-time.After(2 * time.Second):
		select {
		case err := <-firstResult:
			t.Fatalf("resume returned before prompt admission: err=%v prompts=%d messages=%d", err, len(fixture.agent.capturedPrompts), len(fixture.messages.userMessages))
		default:
			t.Fatal("resume did not reach prompt admission")
		}
	}
	require.NoError(t, fixture.svc.ResumeBlockedWakeup(
		context.Background(), "session-wakeup-resume", fixture.hold.Revision,
	))
	close(releasePrompt)
	require.NoError(t, <-firstResult)

	require.Len(t, fixture.agent.capturedPrompts, 1)
	prompt := fixture.agent.capturedPrompts[0]
	for _, expected := range []string{
		"Kandev blocked an agent wakeup after Stop.",
		`"scripts/pr-await 6171"`,
		"(exit code 0)",
		`"Read PR checks"`,
	} {
		require.Contains(t, prompt, expected)
	}
	require.Len(t, fixture.messages.userMessages, 1)
	require.Equal(t, prompt, fixture.messages.userMessages[0].content)
	require.Nil(t, fixture.persistedHold(t), "accepted prompt must clear the held revision")

	require.NoError(t, fixture.svc.ResumeBlockedWakeup(
		context.Background(), "session-wakeup-resume", fixture.hold.Revision,
	))
	require.Len(t, fixture.agent.capturedPrompts, 1, "a replay after reload must not send another prompt")
}

func TestBuildWakeupResumePromptDescribesScheduledCause(t *testing.T) {
	prompt := buildWakeupResumePrompt(&models.BlockedWakeupInfo{
		Cause: "scheduled_prompt",
		Title: "Scheduled wakeup",
	})
	require.Contains(t, prompt, "A scheduled wakeup was withheld.")
	require.NotContains(t, prompt, "latest finished job")
	require.NotContains(t, prompt, `"Scheduled wakeup"`)
}

func TestWakeupHoldResumeRecoveryClearsClaimWhenMessageIsAbsent(t *testing.T) {
	fixture := newWakeupResumeFixture(t)
	claimed := *fixture.hold
	claimed.ResumeRequested = true
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		context.Background(), "session-wakeup-resume", models.SessionMetaKeyWakeupHold, &claimed,
	))

	require.NoError(t, fixture.svc.ResumeBlockedWakeup(
		context.Background(), "session-wakeup-resume", fixture.hold.Revision,
	))

	recovered := fixture.persistedHold(t)
	require.NotNil(t, recovered)
	require.False(t, recovered.ResumeRequested,
		"a restarted backend must clear a claim whose deterministic message was never persisted")
	require.Empty(t, fixture.agent.capturedPrompts,
		"recovery must not automatically retry an uncertain resume")
}

func TestWakeupHoldResumeRecoveryKeepsClaimWhenMessageExists(t *testing.T) {
	fixture := newWakeupResumeFixture(t)
	messageID := wakeupResumeMessageID("session-wakeup-resume", fixture.hold.Revision)
	require.NoError(t, fixture.messages.CreateUserMessageIdempotent(
		context.Background(), messageID, "task-wakeup-resume", "resume prompt",
		"session-wakeup-resume", "existing-turn",
		map[string]interface{}{"wakeup_hold_revision": fixture.hold.Revision},
	))
	claimed := *fixture.hold
	claimed.ResumeRequested = true
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		context.Background(), "session-wakeup-resume", models.SessionMetaKeyWakeupHold, &claimed,
	))

	require.NoError(t, fixture.svc.ResumeBlockedWakeup(
		context.Background(), "session-wakeup-resume", fixture.hold.Revision,
	))
	require.True(t, fixture.persistedHold(t).ResumeRequested,
		"a persisted deterministic message keeps delivery outcome uncertain")
	require.Empty(t, fixture.agent.capturedPrompts,
		"checking an existing message must not resend the prompt")
}

func TestWakeupHoldResumeClearsDefiniteFailureClaimWithCancelledRequest(t *testing.T) {
	fixture := newWakeupResumeFixture(t)
	promptEntered := make(chan struct{})
	releasePrompt := make(chan struct{})
	dispatchErr := errors.New("provider rejected prompt")
	fixture.agent.promptAgentFunc = func(
		ctx context.Context, _, _ string, _ []v1.MessageAttachment, _ bool,
	) (*executor.PromptResult, error) {
		close(promptEntered)
		<-releasePrompt
		return nil, dispatchErr
	}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- fixture.svc.ResumeBlockedWakeup(ctx, "session-wakeup-resume", fixture.hold.Revision)
	}()

	select {
	case <-promptEntered:
	case <-time.After(2 * time.Second):
		select {
		case err := <-result:
			t.Fatalf("resume returned before prompt admission: err=%v prompts=%d messages=%d", err, len(fixture.agent.capturedPrompts), len(fixture.messages.userMessages))
		default:
			t.Fatal("resume did not reach prompt admission")
		}
	}
	cancel()
	close(releasePrompt)
	require.Error(t, <-result)

	require.Eventually(t, func() bool {
		hold := fixture.persistedHold(t)
		return hold != nil && !hold.ResumeRequested
	}, 2*time.Second, 10*time.Millisecond, "a cancelled request must not leave the resume claim stuck")
	require.Len(t, fixture.agent.capturedPrompts, 1)
	fixture.agent.promptAgentFunc = nil
	require.NoError(t, fixture.svc.ResumeBlockedWakeup(
		context.Background(), "session-wakeup-resume", fixture.hold.Revision,
	))
	require.Len(t, fixture.agent.capturedPrompts, 2, "a definite failure may be retried after the claim clears")
	require.Len(t, fixture.messages.userMessages, 1, "retry must not create a duplicate visible message")
}

func TestWakeupHoldResumeRejectsChangedRevisionBeforeDispatch(t *testing.T) {
	fixture := newWakeupResumeFixture(t)
	replacement := &models.WakeupHold{
		Revision: "replacement-revision",
		State:    models.WakeupHoldStateBlocked,
		Blocked:  &models.BlockedWakeupInfo{Title: "new job"},
	}
	require.NoError(t, fixture.repo.SetSessionMetadataKey(
		context.Background(), "session-wakeup-resume", models.SessionMetaKeyWakeupHold, replacement,
	))
	err := fixture.svc.validateWakeupResumeClaim(
		context.Background(), "session-wakeup-resume", fixture.hold.Revision,
	)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "changed before resume dispatch"), err)
	require.False(t, errors.Is(err, context.Canceled))
	require.Empty(t, fixture.agent.capturedPrompts)
	hold := fixture.persistedHold(t)
	require.Equal(t, replacement.Revision, hold.Revision)
	require.False(t, hold.ResumeRequested)
}
