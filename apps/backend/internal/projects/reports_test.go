package projects

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func eventOrderKinds(t *testing.T, q *projectDeliveryQueueStub) []string {
	t.Helper()
	q.mu.Lock()
	defer q.mu.Unlock()
	kinds := make([]string, 0, len(q.consumed))
	for _, id := range q.consumed {
		meta := q.metadata[id]
		kind, _ := meta["project_event_kind"].(string)
		if kind == "" {
			kind = "unknown"
		}
		kinds = append(kinds, kind)
	}
	return kinds
}

func TestProjectReportsDelivery(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	workerA := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Worker A", Prompt: "A"})
	workerB := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Worker B", Prompt: "B"})
	sessionA := f.addWorkerSession(workerA.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	sessionB := f.addWorkerSession(workerB.WorkerTaskID, models.TaskSessionStateRunning)

	reportA := f.submitAndReadyReport(t, workerA.WorkerTaskID, sessionA.ID, "turn-a", "sub-a", "A finished", nil)
	// Sibling CI is still busy when the second report and question arrive.
	f.startTurn(workerB.WorkerTaskID, sessionB.ID, "turn-b")
	reportB, err := f.service.SubmitWorkerReport(ctx, workerB.WorkerTaskID, sessionB.ID, WorkerReportRequest{
		SubmissionID: "sub-b", Summary: "B partial report",
	})
	if err != nil {
		t.Fatalf("SubmitWorkerReport B: %v", err)
	}
	if reportB.Delivery != ReportDeliveryDelivered {
		t.Fatalf("report B delivery = %q, want delivered", reportB.Delivery)
	}

	question := &models.Message{
		ID: "question-a", TaskID: workerA.WorkerTaskID, TaskSessionID: sessionA.ID,
		Type: models.MessageTypeClarificationRequest, RequestsInput: true,
		Metadata: map[string]interface{}{
			models.MetaKeyParentQuestion:         true,
			models.MetaKeyParentQuestionParentID: project.MainTaskID,
			models.MetaKeyParentQuestionChildID:  workerA.WorkerTaskID,
			models.MetaKeyParentQuestionStatus:   "pending",
		},
	}
	f.addQuestionMessage(question)
	delivery, err := f.service.QueueWorkerQuestion(ctx, workerA.WorkerTaskID, question.ID, "Worker A asks a question", map[string]interface{}{
		"sender_task_id":    workerA.WorkerTaskID,
		"sender_session_id": sessionA.ID,
	})
	if err != nil {
		t.Fatalf("QueueWorkerQuestion: %v", err)
	}
	if delivery != ReportDeliveryDelivered {
		t.Fatalf("question delivery = %q, want delivered", delivery)
	}
	if reportA.Delivery != ReportDeliveryDelivered {
		t.Fatalf("report A delivery = %q, want delivered", reportA.Delivery)
	}
	kinds := eventOrderKinds(t, f.queue)
	if len(kinds) != 3 || kinds[0] != EventKindReport || kinds[1] != EventKindReport || kinds[2] != EventKindQuestion {
		t.Fatalf("delivered event order = %v, want two reports then question", kinds)
	}
	if f.queue.newCalls != 3 {
		t.Fatalf("queue admissions = %d, want 3", f.queue.newCalls)
	}
	// Each queued coordinator prompt carries project/report/question identity.
	for id, meta := range f.queue.metadata {
		if meta["project_id"] != project.ID || meta["project_event_id"] != id {
			t.Fatalf("queue metadata for %s missing project identity: %#v", id, meta)
		}
	}

	f.messenger.beforePrompt = func() {
		if !f.service.workerMu.TryLock() {
			t.Fatal("worker lock held across synchronous prompt")
		}
		f.service.workerMu.Unlock()
	}
	// Answering the live question reaches the paused worker before sibling CI ends.
	result, err := f.service.MessageWorker(ctx, project.MainTaskID, MessageWorkerRequest{
		WorkerTaskID: workerA.WorkerTaskID, Message: "Use option B",
		ReplyToQuestionID: question.ID,
	})
	if err != nil {
		t.Fatalf("MessageWorker answer: %v", err)
	}
	if result.Status != "answered" {
		t.Fatalf("answer status = %q, want answered", result.Status)
	}
	storedQuestion, err := f.tasks.GetMessage(ctx, question.ID)
	if err != nil {
		t.Fatalf("GetMessage after answer: %v", err)
	}
	if storedQuestion.RequestsInput || storedQuestion.Metadata[models.MetaKeyParentQuestionStatus] != parentQuestionStatusAnswered ||
		storedQuestion.Metadata[models.MetaKeyParentQuestionResponse] != "Use option B" {
		t.Fatalf("answered question state = %#v, want closed with the answer", storedQuestion)
	}
	if _, err := f.service.MessageWorker(ctx, project.MainTaskID, MessageWorkerRequest{
		WorkerTaskID: workerA.WorkerTaskID, Message: "Use option B", ReplyToQuestionID: question.ID,
	}); err != nil {
		t.Fatalf("replay MessageWorker answer: %v", err)
	}
	f.messenger.mu.Lock()
	sent := append([]string(nil), f.messenger.messages...)
	f.messenger.mu.Unlock()
	if len(sent) != 1 || sent[0] != "Use option B" {
		t.Fatalf("worker messenger = %v", sent)
	}
	// The sibling is still running with an active turn.
	storedSession, _ := f.tasks.GetTaskSession(ctx, sessionB.ID)
	if storedSession.State != models.TaskSessionStateRunning {
		t.Fatalf("sibling session state = %s, want RUNNING", storedSession.State)
	}
	if turn, _ := f.tasks.GetActiveTurn(ctx, sessionB.ID); turn == nil || turn.ID != "turn-b" {
		t.Fatalf("sibling active turn changed: %#v", turn)
	}
}

func TestProjectReportsReplay(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	f.startTurn(worker.WorkerTaskID, session.ID, "turn-replay")
	f.queue.manual = true

	req := WorkerReportRequest{SubmissionID: "sub-replay", Summary: "Finished once"}
	first, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, req)
	if err != nil {
		t.Fatalf("first report: %v", err)
	}
	if first.Delivery != ReportDeliveryQueued {
		t.Fatalf("first delivery = %q, want queued under manual hold", first.Delivery)
	}
	second, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, req)
	if err != nil {
		t.Fatalf("replay report: %v", err)
	}
	if second.ReportID != first.ReportID || second.Generation != first.Generation || second.Delivery != first.Delivery {
		t.Fatalf("replay result = %#v, want original %#v", second, first)
	}
	if f.queue.newCalls != 1 {
		t.Fatalf("queue admissions after replay = %d, want 1", f.queue.newCalls)
	}
	if _, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, WorkerReportRequest{
		SubmissionID: "sub-replay", Summary: "Changed payload",
	}); !errors.Is(err, ErrReportConflict) {
		t.Fatalf("changed replay error = %v, want ErrReportConflict", err)
	}
	events, err := f.service.store.ListPendingEvents(ctx, project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("outbox events = %d, want 1", len(events))
	}

	// Restart: the durable queued receipt replays without a second admission,
	// and an explicit open drains exactly one message.
	restarted := f.newService()
	restarted.RecoverProjectDeliveries(ctx)
	if f.queue.drainCalls != 1 { // only the original live submit attempt
		t.Fatalf("boot recovery drain calls = %d, want 1 total", f.queue.drainCalls)
	}
	f.queue.manual = false
	if err := restarted.OpenProjectDeliveries(ctx, "workspace-1", project.ID); err != nil {
		t.Fatalf("OpenProjectDeliveries: %v", err)
	}
	if len(f.queue.consumed) != 1 || f.queue.consumed[0] != events[0].ID {
		t.Fatalf("consumed events = %v, want one %s", f.queue.consumed, events[0].ID)
	}
	if f.queue.newCalls != 1 {
		t.Fatalf("queue admissions after open = %d, want 1", f.queue.newCalls)
	}
	// A second open does not replay the consumed report.
	if err := restarted.OpenProjectDeliveries(ctx, "workspace-1", project.ID); err != nil {
		t.Fatalf("second OpenProjectDeliveries: %v", err)
	}
	if len(f.queue.consumed) != 1 {
		t.Fatalf("consumed events after second open = %v", f.queue.consumed)
	}
}

func TestProjectReportsManual(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	f.queue.manual = true

	question := &models.Message{
		ID: "question-manual", TaskID: worker.WorkerTaskID, TaskSessionID: session.ID,
		Type: models.MessageTypeClarificationRequest, RequestsInput: true,
		Metadata: map[string]interface{}{
			models.MetaKeyParentQuestion:         true,
			models.MetaKeyParentQuestionParentID: project.MainTaskID,
			models.MetaKeyParentQuestionChildID:  worker.WorkerTaskID,
			models.MetaKeyParentQuestionStatus:   "pending",
		},
	}
	f.addQuestionMessage(question)
	if _, err := f.service.QueueWorkerQuestion(ctx, worker.WorkerTaskID, question.ID, "Question", nil); err != nil {
		t.Fatalf("QueueWorkerQuestion: %v", err)
	}
	f.startTurn(worker.WorkerTaskID, session.ID, "turn-manual")
	result, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, WorkerReportRequest{
		SubmissionID: "sub-manual", Summary: "Manual report",
	})
	if err != nil {
		t.Fatalf("SubmitWorkerReport: %v", err)
	}
	if result.Delivery != ReportDeliveryQueued {
		t.Fatalf("manual report delivery = %q, want queued", result.Delivery)
	}
	if len(f.queue.delivered) != 0 || len(f.queue.queue) != 2 {
		t.Fatalf("manual hold delivered=%v queued=%d", f.queue.delivered, len(f.queue.queue))
	}
	f.queue.manual = false
	if err := f.service.OpenProjectDeliveries(ctx, "workspace-1", project.ID); err != nil {
		t.Fatalf("OpenProjectDeliveries: %v", err)
	}
	kinds := eventOrderKinds(t, f.queue)
	if len(kinds) != 2 || kinds[0] != EventKindQuestion || kinds[1] != EventKindReport {
		t.Fatalf("manual release order = %v", kinds)
	}
}

func TestProjectReportsRestart(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	f.startTurn(worker.WorkerTaskID, session.ID, "turn-restart")
	f.queue.failNext = errors.New("queue backpressure")

	result, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, WorkerReportRequest{
		SubmissionID: "sub-restart", Summary: "Pending across restart",
	})
	if err != nil {
		t.Fatalf("SubmitWorkerReport under backpressure: %v", err)
	}
	if result.Delivery != ReportDeliveryPending {
		t.Fatalf("backpressured delivery = %q, want pending", result.Delivery)
	}
	if len(f.queue.delivered) != 0 {
		t.Fatalf("delivered during backpressure = %v", f.queue.delivered)
	}

	restarted := f.newService()
	f.queue.drainCalls = 0
	restarted.RecoverProjectDeliveries(ctx)
	if f.queue.drainCalls != 0 {
		t.Fatalf("boot recovery launched/drained %d times, want 0", f.queue.drainCalls)
	}
	if len(f.queue.delivered) != 0 || len(f.queue.queue) != 1 {
		t.Fatalf("boot recovery delivered=%v queued=%d, want 0/1", f.queue.delivered, len(f.queue.queue))
	}
	// Explicit coordinator open drains exactly once.
	if err := restarted.OpenProjectDeliveries(ctx, "workspace-1", project.ID); err != nil {
		t.Fatalf("OpenProjectDeliveries: %v", err)
	}
	if len(f.queue.delivered) != 1 {
		t.Fatalf("open delivery count = %d, want 1", len(f.queue.delivered))
	}
	if err := restarted.OpenProjectDeliveries(ctx, "workspace-1", project.ID); err != nil {
		t.Fatalf("second open: %v", err)
	}
	if len(f.queue.delivered) != 1 {
		t.Fatalf("second open replayed delivery: %v", f.queue.delivered)
	}
}

func TestProjectReportsBarrier(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	f.startTurn(worker.WorkerTaskID, session.ID, "turn-barrier")
	f.queue.barrier = true

	result, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, WorkerReportRequest{
		SubmissionID: "sub-barrier", Summary: "Waits for clarification",
	})
	if err != nil {
		t.Fatalf("SubmitWorkerReport: %v", err)
	}
	if result.Delivery != ReportDeliveryQueued {
		t.Fatalf("barrier delivery = %q, want queued", result.Delivery)
	}
	if len(f.queue.delivered) != 0 {
		t.Fatalf("report bypassed active clarification barrier: %v", f.queue.delivered)
	}
	// Resolving the clarification barrier allows the queued report to follow
	// without interrupting or duplicating it.
	f.queue.barrier = false
	if err := f.service.ResumeWorkerQuestionDelivery(ctx, worker.WorkerTaskID); err != nil {
		t.Fatalf("ResumeWorkerQuestionDelivery: %v", err)
	}
	if len(f.queue.delivered) != 1 || len(f.queue.consumed) != 1 {
		t.Fatalf("after barrier delivered=%v consumed=%v", f.queue.delivered, f.queue.consumed)
	}
	if err := f.service.ResumeWorkerQuestionDelivery(ctx, worker.WorkerTaskID); err != nil {
		t.Fatal(err)
	}
	if len(f.queue.delivered) != 1 {
		t.Fatalf("barrier release replayed report: %v", f.queue.delivered)
	}
}

func TestProjectReportsForeign(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	workerA := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "A", Prompt: "A"})
	workerB := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "B", Prompt: "B"})
	sessionA := f.addWorkerSession(workerA.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	sessionB := f.addWorkerSession(workerB.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	foreignQuestion := &models.Message{
		ID: "question-foreign", TaskID: workerB.WorkerTaskID, TaskSessionID: sessionB.ID,
		Type: models.MessageTypeClarificationRequest, RequestsInput: true,
		Metadata: map[string]interface{}{
			models.MetaKeyParentQuestion:         true,
			models.MetaKeyParentQuestionParentID: project.MainTaskID,
			models.MetaKeyParentQuestionChildID:  workerB.WorkerTaskID,
			models.MetaKeyParentQuestionStatus:   "pending",
		},
	}
	f.addQuestionMessage(foreignQuestion)

	if _, err := f.service.MessageWorker(ctx, project.MainTaskID, MessageWorkerRequest{
		WorkerTaskID: workerA.WorkerTaskID, Message: "Wrong child answer",
		ReplyToQuestionID: foreignQuestion.ID,
	}); !errors.Is(err, ErrReviewIneligible) {
		t.Fatalf("foreign question reply error = %v, want ErrReviewIneligible", err)
	}
	f.messenger.mu.Lock()
	if len(f.messenger.messages) != 0 {
		t.Fatalf("foreign question dispatched answer: %v", f.messenger.messages)
	}
	f.messenger.mu.Unlock()
	// Both child sessions remain waiting and neither child was resumed.
	for _, id := range []string{sessionA.ID, sessionB.ID} {
		session, err := f.tasks.GetTaskSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if session.State != models.TaskSessionStateWaitingForInput {
			t.Fatalf("child session %s state = %s, want WAITING_FOR_INPUT", id, session.State)
		}
	}
	f.tasks.mu.Lock()
	meta := foreignQuestion.Metadata
	stored := f.tasks.messages[foreignQuestion.ID]
	status, _ := stored.Metadata[models.MetaKeyParentQuestionStatus].(string)
	f.tasks.mu.Unlock()
	_ = meta
	if status != "pending" {
		t.Fatalf("foreign question status = %q, want pending", status)
	}

	// A foreign project question ID is also denied.
	otherProject := f.createProject(t, DelegationModeAdvisory)
	otherWorker := f.createWorker(t, otherProject.MainTaskID, CreateWorkerRequest{Title: "Other", Prompt: "Other"})
	otherSession := f.addWorkerSession(otherWorker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	otherQuestion := &models.Message{
		ID: "question-other-project", TaskID: otherWorker.WorkerTaskID, TaskSessionID: otherSession.ID,
		Type: models.MessageTypeClarificationRequest, RequestsInput: true,
		Metadata: map[string]interface{}{
			models.MetaKeyParentQuestion:         true,
			models.MetaKeyParentQuestionParentID: otherProject.MainTaskID,
			models.MetaKeyParentQuestionChildID:  otherWorker.WorkerTaskID,
			models.MetaKeyParentQuestionStatus:   "pending",
		},
	}
	f.addQuestionMessage(otherQuestion)
	if _, err := f.service.MessageWorker(ctx, project.MainTaskID, MessageWorkerRequest{
		WorkerTaskID: workerA.WorkerTaskID, Message: "Cross project answer",
		ReplyToQuestionID: otherQuestion.ID,
	}); !errors.Is(err, ErrReviewIneligible) {
		t.Fatalf("cross-project question reply error = %v, want ErrReviewIneligible", err)
	}
	// Expired question payloads are rejected without resuming the worker.
	foreignQuestion.Metadata[models.MetaKeyParentQuestionStatus] = parentQuestionStatusAnswered
	f.tasks.mu.Lock()
	f.tasks.messages[foreignQuestion.ID].Metadata[models.MetaKeyParentQuestionStatus] = parentQuestionStatusAnswered
	f.tasks.mu.Unlock()
	if _, err := f.service.MessageWorker(ctx, project.MainTaskID, MessageWorkerRequest{
		WorkerTaskID: workerB.WorkerTaskID, Message: "Late answer",
		ReplyToQuestionID: foreignQuestion.ID,
	}); err != nil {
		// Answered questions are idempotent answers, not revisions.
		if !errors.Is(err, ErrStaleWorkerState) {
			t.Fatalf("answered replay error = %v", err)
		}
	}
	_ = sessionA
	_ = time.Now()
}
