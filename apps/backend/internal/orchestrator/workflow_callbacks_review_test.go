package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/review"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/workflow/engine"
)

type fakeReviewRunner struct {
	requests []review.RunRequest
	err      error
}

func (f *fakeReviewRunner) Launch(_ context.Context, req review.RunRequest) (*taskmodels.TaskReviewRun, error) {
	f.requests = append(f.requests, req)
	if f.err != nil {
		return nil, f.err
	}
	return &taskmodels.TaskReviewRun{ID: "run-1", TaskID: req.TaskID, Status: taskmodels.ReviewRunPending}, nil
}

type workflowReviewNoticeMessageStore struct {
	MessageCreator
	message       *taskmodels.Message
	messageID     string
	messageTaskID string
	sessionID     string
	writes        int
}

func (s *workflowReviewNoticeMessageStore) GetSessionMessage(_ context.Context, messageID string) (*taskmodels.Message, error) {
	if s.message == nil || s.message.ID != messageID {
		return nil, nil
	}
	return s.message, nil
}

func (s *workflowReviewNoticeMessageStore) CreateSessionLifecycleMessageIdempotent(
	_ context.Context,
	messageID, taskID, _ string, sessionID, messageType string,
	metadata map[string]interface{},
) error {
	s.writes++
	s.messageID = messageID
	s.messageTaskID = taskID
	s.sessionID = sessionID
	s.message = &taskmodels.Message{
		ID: messageID, TaskID: taskID, TaskSessionID: sessionID,
		AuthorType: taskmodels.MessageAuthorAgent, Type: taskmodels.MessageType(messageType),
		Metadata: metadata,
	}
	return nil
}

func reviewCallbackInput(profileID string) engine.ActionInput {
	in := engine.ActionInput{
		Trigger: engine.TriggerOnEnter,
		State:   engine.MachineState{TaskID: "t1", SessionID: "s1"},
		Step:    engine.StepSpec{ID: "step-review", Name: "Review"},
		Action:  engine.Action{Kind: engine.ActionRunCodeReview},
	}
	if profileID != "" {
		in.Action.RunCodeReview = &engine.RunCodeReviewAction{AgentProfileID: profileID}
	}
	return in
}

func TestRunCodeReviewCallback_LaunchesWithStepContext(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step-review")
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	runner := &fakeReviewRunner{}
	svc.reviewRunner = runner

	if _, err := (&runCodeReviewCallback{svc: svc}).Execute(context.Background(), reviewCallbackInput("profile-9")); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if len(runner.requests) != 1 {
		t.Fatalf("expected one launch, got %d", len(runner.requests))
	}
	got := runner.requests[0]
	if got.TaskID != "t1" || got.SessionID != "s1" {
		t.Fatalf("expected the triggering task/session, got %+v", got)
	}
	if got.Trigger != taskmodels.ReviewTriggerWorkflowStep {
		t.Fatalf("expected the workflow_step trigger, got %q", got.Trigger)
	}
	if got.WorkflowStepID != "step-review" {
		t.Fatalf("expected the step id recorded, got %q", got.WorkflowStepID)
	}
	if got.AgentProfileID != "profile-9" {
		t.Fatalf("expected the step's reviewing profile, got %q", got.AgentProfileID)
	}
}

func TestRunCodeReviewCallback_NoProfileUsesUtilityAgentDefault(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step-review")
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	runner := &fakeReviewRunner{}
	svc.reviewRunner = runner

	if _, err := (&runCodeReviewCallback{svc: svc}).Execute(context.Background(), reviewCallbackInput("")); err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if runner.requests[0].AgentProfileID != "" {
		t.Fatalf("expected an empty profile so the code-review utility agent is used, got %q",
			runner.requests[0].AgentProfileID)
	}
}

func TestRunCodeReviewCallback_FailureDoesNotBlockStepEntry(t *testing.T) {
	// A task must never get stuck in a step because no reviewer was configured
	// or the provider was down; the run row carries the reason instead.
	for name, cause := range map[string]error{
		"no capable agent":  review.ErrAgentUnavailable,
		"nothing to review": review.ErrNoChanges,
		"workspace down":    review.ErrWorkspaceUnavailable,
		"unexpected":        errors.New("boom"),
	} {
		t.Run(name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s1", "step-review")
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
			svc.reviewRunner = &fakeReviewRunner{err: cause}

			result, err := (&runCodeReviewCallback{svc: svc}).Execute(context.Background(), reviewCallbackInput(""))
			if err != nil {
				t.Fatalf("a review failure must not fail step entry, got %v", err)
			}
			if result.DataPatch != nil {
				t.Fatalf("expected no workflow data patch, got %+v", result.DataPatch)
			}
		})
	}
}

func TestRunCodeReviewCallback_ReplayedSkipDoesNotLaunchAndNewEntryDoes(t *testing.T) {
	repo := setupTestRepo(t)
	seedSession(t, repo, "t1", "s1", "step-review")
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	runner := &fakeReviewRunner{err: &review.NoChangesError{SessionID: "s-resolved"}}
	store := &workflowReviewNoticeMessageStore{}
	svc.reviewRunner = runner
	svc.messageCreator = store
	callback := &runCodeReviewCallback{svc: svc}
	in := reviewCallbackInput("")
	in.EntryID = "entry-42"

	if _, err := callback.Execute(context.Background(), in); err != nil {
		t.Fatalf("initial Execute returned error: %v", err)
	}
	if store.writes != 1 || store.sessionID != "s-resolved" {
		t.Fatalf("notice writes = %d, session = %q; want one notice on resolved session", store.writes, store.sessionID)
	}
	if store.messageID != "workflow-review-no-changes:t1:entry-42" {
		t.Fatalf("notice id = %q, want stable entry identity", store.messageID)
	}

	// The diff can change after the skipped notice is committed. A redelivery
	// of this entry must not launch review inference against that new diff.
	runner.err = nil
	if _, err := callback.Execute(context.Background(), in); err != nil {
		t.Fatalf("replayed Execute returned error: %v", err)
	}
	if len(runner.requests) != 1 {
		t.Fatalf("replayed entry launches = %d, want only the original attempt", len(runner.requests))
	}

	// A later arrival has a different durable entry ID and can launch normally.
	in.EntryID = "entry-43"
	if _, err := callback.Execute(context.Background(), in); err != nil {
		t.Fatalf("new-entry Execute returned error: %v", err)
	}
	if len(runner.requests) != 2 || runner.requests[1].EntryID != "entry-43" {
		t.Fatalf("new-entry launch requests = %+v, want one launch for entry-43", runner.requests)
	}
}

func TestRunCodeReviewCallback_FailsClosedForMismatchedNoticeReplay(t *testing.T) {
	for name, mutate := range map[string]func(*taskmodels.Message){
		"different task": func(message *taskmodels.Message) { message.TaskID = "other-task" },
		"different author": func(message *taskmodels.Message) {
			message.AuthorType = taskmodels.MessageAuthorUser
		},
		"different kind": func(message *taskmodels.Message) {
			message.Metadata["kind"] = "other_status"
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo := setupTestRepo(t)
			seedSession(t, repo, "t1", "s1", "step-review")
			svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
			runner := &fakeReviewRunner{}
			store := &workflowReviewNoticeMessageStore{message: &taskmodels.Message{
				ID: "workflow-review-no-changes:t1:entry-42", TaskID: "t1", TaskSessionID: "s1",
				AuthorType: taskmodels.MessageAuthorAgent, Type: taskmodels.MessageTypeStatus,
				Metadata: map[string]interface{}{
					"kind": "workflow_review_skipped", "workflow_entry_id": "entry-42", "workflow_step_id": "step-review",
				},
			}}
			mutate(store.message)
			svc.reviewRunner = runner
			svc.messageCreator = store

			in := reviewCallbackInput("")
			in.EntryID = "entry-42"
			if _, err := (&runCodeReviewCallback{svc: svc}).Execute(context.Background(), in); err != nil {
				t.Fatalf("Execute returned error: %v", err)
			}
			if len(runner.requests) != 0 {
				t.Fatalf("mismatched notice launched a review: %+v", runner.requests)
			}
		})
	}
}

func TestBuildWorkflowCallbacks_RegistersRunCodeReviewOnlyWhenWired(t *testing.T) {
	repo := setupTestRepo(t)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})

	if _, found := buildWorkflowCallbacks(svc).Get(engine.ActionRunCodeReview); found {
		t.Fatal("run_code_review must not be registered without a review runner")
	}

	svc.reviewRunner = &fakeReviewRunner{}
	if _, found := buildWorkflowCallbacks(svc).Get(engine.ActionRunCodeReview); !found {
		t.Fatal("run_code_review must be registered once the review runner is wired")
	}
}
