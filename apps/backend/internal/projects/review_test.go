package projects

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type readDuringCreation struct {
	*lifecycleTasksStub
	service       *Service
	readReviewErr error
}

func (r *readDuringCreation) CreateAgentProjectTask(ctx context.Context, req *taskservice.CreateTaskRequest) (taskservice.CreateTaskResult, error) {
	result, err := r.lifecycleTasksStub.CreateAgentProjectTask(ctx, req)
	if err == nil {
		_, err = r.service.Get(ctx, req.WorkspaceID, req.AgentProjectID)
		if err == nil {
			_, r.readReviewErr = r.service.store.GetReview(ctx, result.Task.ID)
		}
	}
	return result, err
}

func TestProjectReviewCreate(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)

	first := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Default worker", Prompt: "One"})
	if first.AutoArchive {
		t.Fatal("default worker auto_archive = true, want false")
	}
	second := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{
		Title: "Opted worker", Prompt: "Two", AutoArchive: true,
	})
	if !second.AutoArchive {
		t.Fatal("opted worker auto_archive = false, want true")
	}
	// Re-reading detail keeps the immutable per-worker setting.
	reloadedFirst, err := f.service.GetWorker(ctx, project.MainTaskID, first.WorkerTaskID)
	if err != nil || reloadedFirst.AutoArchive {
		t.Fatalf("reloaded first worker = %#v, %v", reloadedFirst, err)
	}
	reloadedSecond, err := f.service.GetWorker(ctx, project.MainTaskID, second.WorkerTaskID)
	if err != nil || !reloadedSecond.AutoArchive {
		t.Fatalf("reloaded second worker = %#v, %v", reloadedSecond, err)
	}
	review, err := f.service.store.GetReview(ctx, second.WorkerTaskID)
	if err != nil || !review.AutoArchive {
		t.Fatalf("stored second review = %#v, %v", review, err)
	}
}

func TestProjectReviewConcurrentReadKeepsCreationChoice(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	readTasks := &readDuringCreation{lifecycleTasksStub: f.tasks, service: f.service}
	f.service.tasks = readTasks

	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{
		Title: "Opted worker", Prompt: "Run", AutoArchive: true,
	})
	if !worker.AutoArchive {
		t.Fatal("created worker auto_archive = false, want true")
	}
	actual, err := f.service.store.GetReview(ctx, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if !actual.AutoArchive {
		t.Fatal("project read erased the worker's auto_archive choice")
	}
	if !errors.Is(readTasks.readReviewErr, ErrWorkerNotFound) {
		t.Fatalf("project read initialized a missing worker review: %v", readTasks.readReviewErr)
	}
}

func TestProjectReviewRace(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Racing worker", Prompt: "Race"})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-1", "sub-1", "Revision one", []string{"https://example.com/result"})
	view, err := f.service.GetWorker(ctx, project.MainTaskID, worker.WorkerTaskID)
	if err != nil || view.LatestReportSummary != "Revision one" || !slices.Equal(view.LatestReportArtifacts, []string{"https://example.com/result"}) {
		t.Fatalf("worker review did not expose the submitted report: %#v, %v", view, err)
	}

	changed, err := f.service.RequestChangesByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "changes-1", Message: "Please tighten the change",
	})
	if err != nil {
		t.Fatalf("RequestChangesByCoordinator: %v", err)
	}
	if changed.Generation != report.Generation+1 || changed.ReviewState != WorkerStateWorking || changed.LatestReportID != nil {
		t.Fatalf("worker after queued revision = %#v", changed)
	}

	foreign := f.createProject(t, DelegationModeAdvisory)
	if _, err := f.service.RequestChangesByCoordinator(ctx, foreign.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "changes-1", Message: "Please tighten the change",
	}); !errors.Is(err, ErrInvalidProject) {
		t.Fatalf("cross-project action replay = %v, want ErrInvalidProject", err)
	}

	if _, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "accept-stale",
	}); !errors.Is(err, ErrStaleWorkerState) {
		t.Fatalf("stale acceptance error = %v, want ErrStaleWorkerState", err)
	}
	history, _, err := f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 0 {
		t.Fatalf("stale acceptance created history: %#v", history)
	}

	// Operator chat advances generation once on admission and invalidates the
	// previous revision before the next prompt executes.
	report2 := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-2", "sub-2", "Revision two", nil)
	if err := f.service.AdmitOperatorWorkerInput(ctx, project.WorkspaceID, project.ID, worker.WorkerTaskID, "continue"); err != nil {
		t.Fatalf("AdmitOperatorWorkerInput: %v", err)
	}
	afterChat, err := f.service.GetWorker(ctx, project.MainTaskID, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if afterChat.Generation != report2.Generation+1 || afterChat.ReviewState != WorkerStateWorking {
		t.Fatalf("worker after operator chat = %#v", afterChat)
	}
	if _, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report2.ReportID, Generation: report2.Generation,
		RequestID: "accept-old-chat",
	}); !errors.Is(err, ErrStaleWorkerState) {
		t.Fatalf("acceptance after chat error = %v, want ErrStaleWorkerState", err)
	}
	if err := f.service.AdmitOperatorWorkerInput(ctx, project.WorkspaceID, project.ID, worker.WorkerTaskID, "again"); err != nil {
		t.Fatal(err)
	}
	again, _ := f.service.GetWorker(ctx, project.MainTaskID, worker.WorkerTaskID)
	if again.Generation != afterChat.Generation+1 {
		t.Fatalf("second chat admission generation = %d, want %d", again.Generation, afterChat.Generation+1)
	}
}

func TestProjectWorkerActionAdmissionFailurePreservesReviewAndRetries(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Admission", Prompt: "Work"})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-admit", "sub-admit", "Ready for review", nil)

	f.messenger.err = errors.New("queue admission failed")
	revision := WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "revision-admission-1", Message: "Please revise the result",
	}
	if _, err := f.service.RequestChangesByCoordinator(ctx, project.MainTaskID, revision); err == nil {
		t.Fatal("request changes succeeded despite queue admission failure")
	}
	unchanged, err := f.service.store.GetReview(ctx, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Generation != report.Generation || unchanged.State != WorkerStateReviewable || unchanged.LatestReportID != report.ReportID {
		t.Fatalf("review after failed revision admission = %#v", unchanged)
	}
	if _, _, found, err := f.service.store.GetWorkerAction(ctx, worker.WorkerTaskID, revision.RequestID); err != nil || found {
		t.Fatalf("failed revision action record: found=%t err=%v", found, err)
	}
	f.messenger.err = nil
	changed, err := f.service.RequestChangesByCoordinator(ctx, project.MainTaskID, revision)
	if err != nil {
		t.Fatalf("retry request changes: %v", err)
	}
	if changed.Generation != report.Generation+1 || changed.ReviewState != WorkerStateWorking || changed.LatestReportID != nil {
		t.Fatalf("worker after successful revision admission = %#v", changed)
	}
	replayed, err := f.service.RequestChangesByCoordinator(ctx, project.MainTaskID, revision)
	if err != nil || replayed.Generation != changed.Generation {
		t.Fatalf("replay request changes = %#v, %v", replayed, err)
	}
	f.messenger.mu.Lock()
	queueIDs := append([]string(nil), f.messenger.queueIDs...)
	messages := append([]string(nil), f.messenger.messages...)
	f.messenger.mu.Unlock()
	if len(queueIDs) != 2 || queueIDs[0] != queueIDs[1] {
		t.Fatalf("revision queue IDs = %v, want same stable ID on retry", queueIDs)
	}
	if len(messages) != 1 || messages[0] != revision.Message {
		t.Fatalf("revision messages = %v, want one admitted message", messages)
	}
}

func TestProjectWorkerFollowupAdmissionFailurePreservesReviewAndRetries(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Follow-up", Prompt: "Work"})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-followup", "sub-followup", "Ready for review", nil)
	request := MessageWorkerRequest{WorkerTaskID: worker.WorkerTaskID, Message: "Continue with one fix", RequestID: "followup-admission-1"}

	f.messenger.err = errors.New("queue admission failed")
	if _, err := f.service.MessageWorker(ctx, project.MainTaskID, request); err == nil {
		t.Fatal("worker follow-up succeeded despite queue admission failure")
	}
	unchanged, err := f.service.store.GetReview(ctx, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Generation != report.Generation || unchanged.State != WorkerStateReviewable || unchanged.LatestReportID != report.ReportID {
		t.Fatalf("review after failed follow-up admission = %#v", unchanged)
	}
	if _, _, found, err := f.service.store.GetWorkerAction(ctx, worker.WorkerTaskID, request.RequestID); err != nil || found {
		t.Fatalf("failed follow-up action record: found=%t err=%v", found, err)
	}
	f.messenger.err = nil
	result, err := f.service.MessageWorker(ctx, project.MainTaskID, request)
	if err != nil || result.Status != "queued" {
		t.Fatalf("retry worker follow-up = %#v, %v", result, err)
	}
	review, err := f.service.store.GetReview(ctx, worker.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if review.Generation != report.Generation+1 || review.State != WorkerStateWorking || review.LatestReportID != "" {
		t.Fatalf("review after successful follow-up = %#v", review)
	}
	if _, err := f.service.MessageWorker(ctx, project.MainTaskID, request); err != nil {
		t.Fatalf("replay worker follow-up: %v", err)
	}
	f.messenger.mu.Lock()
	queueIDs := append([]string(nil), f.messenger.queueIDs...)
	messages := append([]string(nil), f.messenger.messages...)
	f.messenger.mu.Unlock()
	if len(queueIDs) != 2 || queueIDs[0] != queueIDs[1] {
		t.Fatalf("follow-up queue IDs = %v, want same stable ID on retry", queueIDs)
	}
	if len(messages) != 1 || messages[0] != request.Message {
		t.Fatalf("follow-up messages = %v, want one admitted message", messages)
	}
}

func TestProjectReviewOrdinary(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Ordinary", Prompt: "Work"})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report1 := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-ord-1", "sub-ord-1", "First done", nil)

	if _, err := f.service.RequestChangesByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report1.ReportID, Generation: report1.Generation,
		RequestID: "ord-changes-1", Message: "Revise once",
	}); err != nil {
		t.Fatalf("first request changes: %v", err)
	}
	report2 := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-ord-2", "sub-ord-2", "Second done", nil)
	accepted, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report2.ReportID, Generation: report2.Generation,
		RequestID: "ord-accept-2",
	})
	if err != nil {
		t.Fatalf("accept revision two: %v", err)
	}
	if accepted.ReviewState != WorkerStateAccepted || !slices.Contains(accepted.AllowedActions, ActionAllowedRequestChanges) ||
		!slices.Contains(accepted.AllowedActions, ActionAllowedArchive) {
		t.Fatalf("accepted ordinary worker = %#v", accepted)
	}
	if len(f.lifecycle.archiveCalls) != 0 {
		t.Fatalf("ordinary worker auto-archived: %#v", f.lifecycle.archiveCalls)
	}
	// Replaying the identical action request returns the recorded result.
	replay, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report2.ReportID, Generation: report2.Generation,
		RequestID: "ord-accept-2",
	})
	if err != nil || replay.ReviewState != WorkerStateAccepted || replay.Generation != accepted.Generation {
		t.Fatalf("accept replay = %#v, %v", replay, err)
	}
	history, next, err := f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || next != "" || history[0].ReportID != report2.ReportID ||
		history[0].WorkerTaskID != worker.WorkerTaskID || history[0].Generation != report2.Generation {
		t.Fatalf("history after first acceptance = %#v cursor=%q", history, next)
	}
	if history[0].HistoryLink != "/t/"+worker.WorkerTaskID+"?report="+report2.ReportID {
		t.Fatalf("history link = %q", history[0].HistoryLink)
	}

	// Accepted ordinary workers allow a later revision while retaining the
	// previous handoff and the same worker identity.
	revised, err := f.service.RequestChangesByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report2.ReportID, Generation: report2.Generation,
		RequestID: "ord-changes-2", Message: "Revise again",
	})
	if err != nil {
		t.Fatalf("request changes after accept: %v", err)
	}
	if revised.WorkerTaskID != worker.WorkerTaskID || revised.ReviewState != WorkerStateWorking ||
		revised.Generation != report2.Generation+1 {
		t.Fatalf("revised ordinary worker = %#v", revised)
	}
	history, _, err = f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ReportID != report2.ReportID {
		t.Fatalf("history did not retain handoff after revise: %#v", history)
	}
}

func TestProjectReviewIneligible(t *testing.T) {
	ctx := context.Background()

	t.Run("failed turn", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		f.startTurn(worker.WorkerTaskID, session.ID, "turn-fail")
		report, err := f.service.SubmitWorkerReport(ctx, worker.WorkerTaskID, session.ID, WorkerReportRequest{
			SubmissionID: "sub-fail", Summary: "Failed",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.service.MarkWorkerReportReady(ctx, session.ID, "turn-fail"); err != nil {
			t.Fatal(err)
		}
		pending, _ := f.service.GetWorker(ctx, project.MainTaskID, worker.WorkerTaskID)
		if pending.ReviewState != WorkerStateWorking {
			t.Fatalf("active turn report promoted early: %s", pending.ReviewState)
		}
		f.completeTurn("turn-fail", map[string]interface{}{"outcome": "failed"})
		if err := f.service.MarkWorkerReportReady(ctx, session.ID, "turn-fail"); err != nil {
			t.Fatal(err)
		}
		view, _ := f.service.GetWorker(ctx, project.MainTaskID, worker.WorkerTaskID)
		if view.ReviewState != WorkerStateWorking {
			t.Fatalf("failed turn promoted to %s", view.ReviewState)
		}
		if _, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "accept-failed",
		}); !errors.Is(err, ErrReviewIneligible) && !errors.Is(err, ErrStaleWorkerState) {
			t.Fatalf("accept failed turn = %v", err)
		}
		assertNoProjectHandoffs(t, f, project.ID)
	})

	t.Run("pending input and question", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-pending", "sub-pending", "Blocked", nil)
		f.setPendingInput(worker.WorkerTaskID, true)
		if _, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "accept-pending",
		}); !errors.Is(err, ErrReviewIneligible) {
			t.Fatalf("accept pending input = %v, want ErrReviewIneligible", err)
		}
		assertNoProjectHandoffs(t, f, project.ID)
	})

	t.Run("cancelled session", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-cancel", "sub-cancel", "Cancelled", nil)
		f.markWorkerSession(worker.WorkerTaskID, session.ID, models.TaskSessionStateCancelled)
		if _, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "accept-cancelled",
		}); !errors.Is(err, ErrReviewIneligible) {
			t.Fatalf("accept cancelled session = %v, want ErrReviewIneligible", err)
		}
		assertNoProjectHandoffs(t, f, project.ID)
	})

	t.Run("missing parent", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-parent", "sub-parent", "Orphan", nil)
		f.tasks.mu.Lock()
		now := time.Now().UTC()
		f.tasks.tasks[project.MainTaskID].ArchivedAt = &now
		f.tasks.mu.Unlock()
		if _, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "accept-orphan",
		}); !errors.Is(err, ErrReviewIneligible) {
			t.Fatalf("accept with archived parent = %v, want ErrReviewIneligible", err)
		}
		assertNoProjectHandoffs(t, f, project.ID)
	})
}

func assertNoProjectHandoffs(t *testing.T, f *workerLifecycleFixture, projectID string) {
	t.Helper()
	items, _, err := f.service.store.ListHistory(context.Background(), projectID, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("unexpected handoffs: %#v", items)
	}
	if len(f.lifecycle.archiveCalls) != 0 {
		t.Fatalf("unexpected archive calls: %#v", f.lifecycle.archiveCalls)
	}
}
