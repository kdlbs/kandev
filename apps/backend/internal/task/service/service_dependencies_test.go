package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	orchmodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestExactTaskRelationCommandsAreIdempotentAndPreserveCycleRules(t *testing.T) {
	ctx := context.Background()
	svc, _, repo := createTestService(t)
	setupTestTask(t, repo)
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-relation-peer", WorkspaceID: "ws-1", WorkflowID: "wf-123",
		WorkflowStepID: "step-123", Title: "Peer", Priority: "medium",
	}); err != nil {
		t.Fatalf("create peer task: %v", err)
	}
	blockers := &mockBlockerRepo{}
	svc.SetBlockerRepository(blockers)
	task, err := svc.tasks.GetTask(ctx, "task-123")
	if err != nil {
		t.Fatalf("get dependent task: %v", err)
	}
	peer, err := svc.tasks.GetTask(ctx, "task-relation-peer")
	if err != nil {
		t.Fatalf("get related task: %v", err)
	}
	request := ExactTaskRelationRequest{
		WorkspaceID: "ws-1", TaskID: task.ID, RelatedTaskID: peer.ID,
		ExpectedTaskResourceVersion:    task.UpdatedAt.UTC().Format(time.RFC3339Nano),
		ExpectedRelatedResourceVersion: peer.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}

	already, err := svc.AddTaskRelationExact(ctx, request)
	if err != nil || already {
		t.Fatalf("first AddTaskRelationExact = already:%t err:%v", already, err)
	}
	already, err = svc.AddTaskRelationExact(ctx, request)
	if err != nil || !already || len(blockers.blockers) != 1 {
		t.Fatalf("replayed AddTaskRelationExact = already:%t edges:%d err:%v", already, len(blockers.blockers), err)
	}
	stale := request
	stale.ExpectedTaskResourceVersion = "2000-01-01T00:00:00Z"
	if _, err := svc.AddTaskRelationExact(ctx, stale); !errors.Is(err, repoerrors.ErrTaskVersionConflict) {
		t.Fatalf("stale AddTaskRelationExact = %v, want task resource version conflict", err)
	}

	cycle := ExactTaskRelationRequest{
		WorkspaceID: "ws-1", TaskID: request.RelatedTaskID, RelatedTaskID: request.TaskID,
		ExpectedTaskResourceVersion:    request.ExpectedRelatedResourceVersion,
		ExpectedRelatedResourceVersion: request.ExpectedTaskResourceVersion,
	}
	if _, err := svc.AddTaskRelationExact(ctx, cycle); err == nil {
		t.Fatal("reverse relation unexpectedly created a dependency cycle")
	}

	already, err = svc.RemoveTaskRelationExact(ctx, request)
	if err != nil || already || len(blockers.blockers) != 0 {
		t.Fatalf("first RemoveTaskRelationExact = already:%t edges:%d err:%v", already, len(blockers.blockers), err)
	}
	already, err = svc.RemoveTaskRelationExact(ctx, request)
	if err != nil || !already || len(blockers.blockers) != 0 {
		t.Fatalf("replayed RemoveTaskRelationExact = already:%t edges:%d err:%v", already, len(blockers.blockers), err)
	}
}

// errBlockerRepo wraps a working repo and fails the forward read on demand, so
// the fail-closed contract can be proven by breaking the store rather than by
// asserting the happy path.
type errBlockerRepo struct {
	*mockBlockerRepo
	failList       bool
	failDependents bool
	readBlockers   func(context.Context) (map[string][]string, error)
}

func (e *errBlockerRepo) ListTaskBlockers(ctx context.Context, taskID string) ([]*orchmodels.TaskBlocker, error) {
	if e.failList {
		return nil, errors.New("boom")
	}
	return e.mockBlockerRepo.ListTaskBlockers(ctx, taskID)
}

func (e *errBlockerRepo) ListBlockersForTasks(ctx context.Context, ids []string) (map[string][]string, error) {
	if e.readBlockers != nil {
		return e.readBlockers(ctx)
	}
	if e.failList {
		return nil, errors.New("boom")
	}
	return e.mockBlockerRepo.ListBlockersForTasks(ctx, ids)
}

func TestBuildDependencyViewsPreservesNonCancellationReadDiagnostics(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		deadline  bool
		readError func(context.Context, context.CancelFunc) error
		wantWarn  int
	}{
		{
			name:     "wrapped deadline remains a warning",
			deadline: true,
			readError: func(ctx context.Context, _ context.CancelFunc) error {
				<-ctx.Done()
				return fmt.Errorf("list blockers deadline: %w", ctx.Err())
			},
			wantWarn: 1,
		},
		{
			name: "database failure concurrent with cancellation remains a warning",
			readError: func(_ context.Context, cancel context.CancelFunc) error {
				cancel()
				return errors.New("sqlite busy")
			},
			wantWarn: 1,
		},
		{
			name: "wrapped request cancellation stays quiet",
			readError: func(_ context.Context, cancel context.CancelFunc) error {
				cancel()
				return fmt.Errorf("list blockers: %w", context.Canceled)
			},
			wantWarn: 0,
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			core, observed := observer.New(zapcore.DebugLevel)
			log, err := logger.NewFromZap(zap.New(core))
			if err != nil {
				t.Fatalf("create observer logger: %v", err)
			}
			svc, _, _ := createTestService(t)
			svc.logger = log
			ctx, cancel := context.WithCancel(context.Background())
			if testCase.deadline {
				cancel()
				ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(time.Second))
			}
			defer cancel()
			readCalls := 0
			svc.SetBlockerRepository(&errBlockerRepo{
				mockBlockerRepo: &mockBlockerRepo{},
				readBlockers: func(readCtx context.Context) (map[string][]string, error) {
					readCalls++
					return nil, testCase.readError(readCtx, cancel)
				},
			})

			views := svc.BuildDependencyViews(ctx, []*models.Task{{ID: "task-cancel-log"}})
			if len(views) != 1 {
				t.Fatalf("BuildDependencyViews returned %d task views, want 1", len(views))
			}
			if readCalls != 1 {
				t.Fatalf("blocker read count = %d, want 1", readCalls)
			}
			if got := observed.FilterLevelExact(zapcore.WarnLevel).Len(); got != testCase.wantWarn {
				t.Fatalf("warning count = %d, want %d", got, testCase.wantWarn)
			}
		})
	}
}

func (e *errBlockerRepo) ListDependentsForTasks(ctx context.Context, ids []string) (map[string][]string, error) {
	if e.failDependents {
		return nil, errors.New("boom")
	}
	return e.mockBlockerRepo.ListDependentsForTasks(ctx, ids)
}

// errTaskRepoOnGetByIDs wraps a working task repository and fails only the
// edge-end resolution read, so the derivation's fail-closed handling of that
// path can be proven without breaking any other repository method it needs.
type errTaskRepoOnGetByIDs struct {
	taskrepo.TaskRepository
}

func (r *errTaskRepoOnGetByIDs) GetTasksByIDs(ctx context.Context, ids []string) ([]*models.Task, error) {
	return nil, errors.New("boom")
}

func setDependencyState(t *testing.T, svc *Service, taskID string, state v1.TaskState) {
	t.Helper()
	task, err := svc.tasks.GetTask(context.Background(), taskID)
	if err != nil || task == nil {
		t.Fatalf("load task %s: %v", taskID, err)
	}
	task.State = state
	if err := svc.tasks.UpdateTask(context.Background(), task); err != nil {
		t.Fatalf("update task %s: %v", taskID, err)
	}
}

func TestDependencyGate_PendingBlocksAndResolvedReleases(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	ctx := context.Background()
	predecessor := mustSeedTask(t, svc, "Predecessor").ID
	dependent := mustSeedTask(t, svc, "Dependent").ID
	if err := svc.AddDependency(ctx, dependent, predecessor); err != nil {
		t.Fatalf("AddDependency: %v", err)
	}

	blocked, reason, err := svc.DependencyGate(ctx, dependent)
	if err != nil || !blocked || reason != BlockedReasonPending {
		t.Fatalf("pending predecessor: blocked=%v reason=%q err=%v; want true/pending/nil", blocked, reason, err)
	}

	setDependencyState(t, svc, predecessor, v1.TaskStateCompleted)
	blocked, reason, err = svc.DependencyGate(ctx, dependent)
	if err != nil || blocked {
		t.Fatalf("resolved predecessor: blocked=%v reason=%q err=%v; want false", blocked, reason, err)
	}
}

// A FAILED predecessor must NOT resolve the edge. This is the deliberate
// divergence from on_children_completed, which counts FAILED as terminal.
func TestDependencyGate_FailedPredecessorKeepsTaskBlocked(t *testing.T) {
	for _, state := range []v1.TaskState{v1.TaskStateFailed, v1.TaskStateCancelled} {
		svc, _ := setupOfficeTest(t)
		svc.SetBlockerRepository(&mockBlockerRepo{})
		ctx := context.Background()
		predecessor := mustSeedTask(t, svc, "Predecessor").ID
		dependent := mustSeedTask(t, svc, "Dependent").ID
		if err := svc.AddDependency(ctx, dependent, predecessor); err != nil {
			t.Fatalf("AddDependency: %v", err)
		}
		setDependencyState(t, svc, predecessor, state)

		blocked, reason, err := svc.DependencyGate(ctx, dependent)
		if err != nil || !blocked || reason != BlockedReasonFailed {
			t.Errorf("%s predecessor: blocked=%v reason=%q err=%v; want true/failed/nil",
				state, blocked, reason, err)
		}
	}
}

// AND semantics: a task with two predecessors stays blocked until BOTH resolve.
func TestDependencyGate_WaitsForEveryPredecessor(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	ctx := context.Background()
	first := mustSeedTask(t, svc, "First").ID
	second := mustSeedTask(t, svc, "Second").ID
	dependent := mustSeedTask(t, svc, "Dependent").ID
	for _, p := range []string{first, second} {
		if err := svc.AddDependency(ctx, dependent, p); err != nil {
			t.Fatalf("AddDependency: %v", err)
		}
	}

	setDependencyState(t, svc, first, v1.TaskStateCompleted)
	if blocked, _, _ := svc.DependencyGate(ctx, dependent); !blocked {
		t.Error("one of two predecessors resolved: want still blocked")
	}
	setDependencyState(t, svc, second, v1.TaskStateCompleted)
	if blocked, _, _ := svc.DependencyGate(ctx, dependent); blocked {
		t.Error("both predecessors resolved: want unblocked")
	}
}

// The gate must fail CLOSED. Proven by breaking the store, not by the happy path:
// failing open would launch work whose predecessor may never have run.
func TestDependencyGate_FailsClosedOnReadError(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &errBlockerRepo{mockBlockerRepo: &mockBlockerRepo{}, failList: true}
	svc.SetBlockerRepository(repo)

	blocked, reason, err := svc.DependencyGate(context.Background(), "any-task")
	if err == nil {
		t.Fatal("expected the read error to be returned")
	}
	if !blocked || reason != BlockedReasonUnknown {
		t.Errorf("read failure: blocked=%v reason=%q; want true/unknown", blocked, reason)
	}
}

func TestBuildDependencyViews_ReportsBothDirections(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	ctx := context.Background()
	a := mustSeedTask(t, svc, "A")
	b := mustSeedTask(t, svc, "B")
	c := mustSeedTask(t, svc, "C")
	// B depends on A; C depends on B. B therefore has one of each direction.
	if err := svc.AddDependency(ctx, b.ID, a.ID); err != nil {
		t.Fatalf("AddDependency(b,a): %v", err)
	}
	if err := svc.AddDependency(ctx, c.ID, b.ID); err != nil {
		t.Fatalf("AddDependency(c,b): %v", err)
	}

	views := svc.BuildDependencyViews(ctx, []*models.Task{b})
	view := views[b.ID]
	if len(view.DependsOn) != 1 || view.DependsOn[0].ID != a.ID {
		t.Errorf("depends_on = %+v; want [%s]", view.DependsOn, a.ID)
	}
	if len(view.Blocks) != 1 || view.Blocks[0].ID != c.ID {
		t.Errorf("blocks = %+v; want [%s]", view.Blocks, c.ID)
	}
	if view.DependsOn[0].Title != "A" {
		t.Errorf("depends_on entry should carry the title for the chip, got %q", view.DependsOn[0].Title)
	}
	if !view.Blocked || view.BlockedReason != BlockedReasonPending {
		t.Errorf("blocked=%v reason=%q; want true/pending", view.Blocked, view.BlockedReason)
	}
	// The far end's workspace id must survive resolution: canvas scope
	// redaction decides admission from it without any extra read.
	if view.DependsOn[0].WorkspaceID != a.WorkspaceID {
		t.Errorf("depends_on[0].WorkspaceID = %q, want %q", view.DependsOn[0].WorkspaceID, a.WorkspaceID)
	}
	if view.Blocks[0].WorkspaceID != c.WorkspaceID {
		t.Errorf("blocks[0].WorkspaceID = %q, want %q", view.Blocks[0].WorkspaceID, c.WorkspaceID)
	}
}

func TestBuildDependencyViewsIncludesRelatedIDs(t *testing.T) {
	ctx := context.Background()
	svc, _, repo := createTestService(t)
	setupTestTask(t, repo)
	if err := repo.CreateTask(ctx, &models.Task{ID: "related-peer", WorkspaceID: "ws-1", WorkflowID: "wf-123", WorkflowStepID: "step-123", Title: "Peer", Priority: "medium"}); err != nil {
		t.Fatal(err)
	}
	relations := newMockRelationRepo()
	if err := relations.AddRelation(ctx, "task-123", "related-peer"); err != nil {
		t.Fatal(err)
	}
	svc.SetRelationRepository(relations)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	views := svc.BuildDependencyViews(ctx, []*models.Task{{ID: "task-123"}})
	got := views["task-123"].Related
	if len(got) != 1 || got[0].ID != "related-peer" {
		t.Fatalf("related IDs = %+v", got)
	}
	if got[0].Title != "Peer" {
		t.Errorf("related entry should carry the title for the chip, got %q", got[0].Title)
	}
	if got[0].Status != "" {
		t.Errorf("related entry should not carry a resolution status, got %q", got[0].Status)
	}
}

// BuildDependencyViews must fail closed too: the board reads dependency state
// through it, and a task reported unblocked on a read failure could be launched.
func TestBuildDependencyViews_FailsClosedOnReadError(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	task := mustSeedTask(t, svc, "A")
	svc.SetBlockerRepository(&errBlockerRepo{mockBlockerRepo: &mockBlockerRepo{}, failList: true})

	views := svc.BuildDependencyViews(context.Background(), []*models.Task{task})
	view := views[task.ID]
	if !view.Blocked || view.BlockedReason != BlockedReasonUnknown {
		t.Errorf("read failure: blocked=%v reason=%q; want true/unknown", view.Blocked, view.BlockedReason)
	}
}

// A nil blocker repository must fail closed too. Today's empty-map return
// means a caller reading a missing key sees the zero-value DependencyView
// (Blocked: false) — indistinguishable from "no edges" — which is exactly the
// silent "not blocked" the fail-closed contract exists to rule out.
func TestBuildDependencyViews_FailsClosedWhenRepositoryUnconfigured(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	task := mustSeedTask(t, svc, "A")

	views := svc.BuildDependencyViews(context.Background(), []*models.Task{task})
	view, ok := views[task.ID]
	if !ok {
		t.Fatalf("BuildDependencyViews omitted %s entirely; a missing key reads as unblocked", task.ID)
	}
	if !view.Blocked || view.BlockedReason != BlockedReasonUnknown {
		t.Errorf("no repository configured: blocked=%v reason=%q; want true/unknown", view.Blocked, view.BlockedReason)
	}
}

// A dependent-direction read failure must fail closed exactly like the
// predecessor-direction failure already covered above.
func TestBuildDependencyViews_FailsClosedOnDependentReadError(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	task := mustSeedTask(t, svc, "A")
	svc.SetBlockerRepository(&errBlockerRepo{mockBlockerRepo: &mockBlockerRepo{}, failDependents: true})

	views := svc.BuildDependencyViews(context.Background(), []*models.Task{task})
	view := views[task.ID]
	if !view.Blocked || view.BlockedReason != BlockedReasonUnknown {
		t.Errorf("dependent read failure: blocked=%v reason=%q; want true/unknown", view.Blocked, view.BlockedReason)
	}
}

// A failure resolving edge-end refs (title/state lookup) must fail the whole
// batch closed too: it fails the derivation for every task in the batch, not
// just the tasks with edges.
func TestBuildDependencyViews_FailsClosedOnEdgeEndResolutionError(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &mockBlockerRepo{}
	svc.SetBlockerRepository(repo)
	ctx := context.Background()
	a := mustSeedTask(t, svc, "A")
	b := mustSeedTask(t, svc, "B")
	if err := svc.AddDependency(ctx, b.ID, a.ID); err != nil {
		t.Fatalf("AddDependency: %v", err)
	}
	svc.tasks = &errTaskRepoOnGetByIDs{TaskRepository: svc.tasks}

	views := svc.BuildDependencyViews(ctx, []*models.Task{b})
	view := views[b.ID]
	if !view.Blocked || view.BlockedReason != BlockedReasonUnknown {
		t.Errorf("edge-end resolution failure: blocked=%v reason=%q; want true/unknown", view.Blocked, view.BlockedReason)
	}
	if len(view.DependsOn) != 0 || len(view.Blocks) != 0 {
		t.Errorf("edge-end resolution failure: depends_on=%+v blocks=%+v; want both empty", view.DependsOn, view.Blocks)
	}
}

func TestAddDependency_RejectsSelfEdge(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	task := mustSeedTask(t, svc, "A")
	if err := svc.AddDependency(context.Background(), task.ID, task.ID); err == nil {
		t.Fatal("expected a self-edge to be rejected")
	}
}

func TestAddDependency_RejectsCrossWorkspaceEdge(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	ctx := context.Background()
	local := mustSeedTask(t, svc, "Local")
	// Move a seeded task to another workspace at the repository layer: CreateTask
	// requires a provisioned workspace, and the point here is only that the
	// validator compares the two tasks' workspaces.
	foreign := mustSeedTask(t, svc, "Foreign")
	foreign.WorkspaceID = "ws-other"
	if err := svc.tasks.UpdateTask(ctx, foreign); err != nil {
		t.Fatalf("move foreign task: %v", err)
	}
	if err := svc.AddDependency(ctx, local.ID, foreign.ID); err == nil {
		t.Fatal("expected a cross-workspace edge to be rejected")
	}
}

func TestRemoveDependency_AbsentEdgeSucceeds(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	if err := svc.RemoveDependency(context.Background(), "a", "b"); err != nil {
		t.Fatalf("removing an absent edge should succeed, got %v", err)
	}
}

func TestResolveStartWhenUnblocked(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name string
		req  *CreateTaskRequest
		want bool
	}{
		{"no dependencies never defers", &CreateTaskRequest{}, false},
		{"no dependencies ignores an explicit true", &CreateTaskRequest{StartWhenUnblocked: &yes}, false},
		// The load-bearing default: agents pass start_agent=true by habit, so a
		// create WITH dependencies must record an intent rather than launch now,
		// or every step of an agent-built chain starts at once.
		{"dependencies default to deferring", &CreateTaskRequest{BlockedBy: []string{"a"}}, true},
		{"explicit false opts out", &CreateTaskRequest{BlockedBy: []string{"a"}, StartWhenUnblocked: &no}, false},
		{"explicit true defers", &CreateTaskRequest{BlockedBy: []string{"a"}, StartWhenUnblocked: &yes}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveStartWhenUnblocked(tc.req); got != tc.want {
				t.Errorf("ResolveStartWhenUnblocked() = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestDependencyStatusForTask_ArchivedCompletionRemainsResolved(t *testing.T) {
	// Archival preserves successful completion without resolving unfinished work.
	if got := DependencyStatusForTask(&models.Task{State: v1.TaskStateCompleted}); got != DependencyResolved {
		t.Errorf("completed = %q; want %q", got, DependencyResolved)
	}
	archivedAt := time.Now().UTC()
	archived := &models.Task{State: v1.TaskStateCompleted, ArchivedAt: &archivedAt}
	if got := DependencyStatusForTask(archived); got != DependencyResolved {
		t.Errorf("archived+completed = %q; want %q", got, DependencyResolved)
	}
	if got := DependencyStatusForTask(nil); got != DependencyPending {
		t.Errorf("nil task = %q; want %q", got, DependencyPending)
	}
}

// Regression coverage for the review findings on PR #2589.

// seedForeignPair creates two tasks in another user's workspace plus one the
// caller owns, so scoping can be exercised on both ends of an edge.
func seedForeignPair(t *testing.T, repo interface {
	CreateWorkspace(context.Context, *models.Workspace) error
	CreateWorkflow(context.Context, *models.Workflow) error
	CreateTask(context.Context, *models.Task) error
	CreateTaskSession(context.Context, *models.TaskSession) error
}) {
	t.Helper()
	seedScopedWorkspaces(t, repo)
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{
		ID: "task-b2", WorkspaceID: "ws-b", WorkflowID: "wf-b", WorkflowStepID: "step-1",
		Title: "B's second", State: v1.TaskStateTODO,
	}); err != nil {
		t.Fatalf("create second foreign task: %v", err)
	}
}

// A caller must not be able to link, unlink, or probe another user's tasks.
// Both IDs are caller-supplied, so guarding only the dependent end would still
// let a caller attach a foreign task as a blocker.
func TestDependencyMutationsAreScopedToTheCaller(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedForeignPair(t, repo)
	svc.SetBlockerRepository(&mockBlockerRepo{})

	if err := svc.AddDependency(ctxAs("user-a"), "task-b", "task-b2"); !errors.Is(err, taskrepo.ErrTaskNotFound) {
		t.Errorf("add between two foreign tasks = %v; want ErrTaskNotFound", err)
	}
	if err := svc.RemoveDependency(ctxAs("user-a"), "task-b", "task-b2"); !errors.Is(err, taskrepo.ErrTaskNotFound) {
		t.Errorf("remove between two foreign tasks = %v; want ErrTaskNotFound", err)
	}
	// The owner is unaffected.
	if err := svc.AddDependency(ctxAs("user-b"), "task-b", "task-b2"); err != nil {
		t.Errorf("owner add = %v; want nil", err)
	}
	// An internal (identity-free) caller stays unscoped, as the orchestrator relies on.
	if err := svc.RemoveDependency(context.Background(), "task-b", "task-b2"); err != nil {
		t.Errorf("internal caller remove = %v; want nil", err)
	}
}

// Two concurrent adds must not each pass a cycle walk that predates the other's
// insert and commit a cycle between them.
func TestAddDependencyConcurrentInsertsCannotCreateACycle(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &mockBlockerRepo{}
	svc.SetBlockerRepository(repo)
	ctx := context.Background()
	a := mustSeedTask(t, svc, "A").ID
	b := mustSeedTask(t, svc, "B").ID

	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); errs[0] = svc.AddDependency(ctx, a, b) }()
	go func() { defer wg.Done(); errs[1] = svc.AddDependency(ctx, b, a) }()
	wg.Wait()

	accepted := 0
	for _, err := range errs {
		if err == nil {
			accepted++
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d of 2 opposing edges; exactly one must win", accepted)
	}
	// Belt and braces: the surviving graph must not block both ways.
	aBlocked, _, _ := svc.DependencyGate(ctx, a)
	bBlocked, _, _ := svc.DependencyGate(ctx, b)
	if aBlocked && bBlocked {
		t.Error("both tasks blocked by each other: a cycle was committed")
	}
}

// A dangling edge (predecessor row gone because delete-time cleanup failed)
// must not block its dependent forever, while a genuine read FAILURE still
// fails closed.
func TestDependencyGateIgnoresDanglingEdgeButFailsClosedOnError(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &mockBlockerRepo{}
	svc.SetBlockerRepository(repo)
	ctx := context.Background()
	dependent := mustSeedTask(t, svc, "Dependent").ID

	// Edge pointing at a task that does not exist, as a failed cleanup leaves.
	if err := repo.CreateTaskBlocker(ctx, &orchmodels.TaskBlocker{
		TaskID: dependent, BlockerTaskID: "deleted-task-id",
	}); err != nil {
		t.Fatalf("seed dangling edge: %v", err)
	}
	blocked, reason, err := svc.DependencyGate(ctx, dependent)
	if err != nil {
		t.Fatalf("gate returned error: %v", err)
	}
	if blocked {
		t.Errorf("dangling edge blocked the task (reason=%q); a deleted predecessor can never complete", reason)
	}

	// A read error is different and must still fail closed.
	svc.SetBlockerRepository(&errBlockerRepo{mockBlockerRepo: &mockBlockerRepo{}, failList: true})
	blocked, reason, err = svc.DependencyGate(ctx, dependent)
	if err == nil || !blocked || reason != BlockedReasonUnknown {
		t.Errorf("read failure: blocked=%v reason=%q err=%v; want true/unknown/non-nil", blocked, reason, err)
	}
}

// The derived projection must drop a dangling edge too, so the board does not
// render a blocked badge for a predecessor that no longer exists. Coverage
// spans both directions: a removed predecessor must vanish from depends_on,
// and a removed dependent must vanish from blocks.
func TestBuildDependencyViewsDropsDanglingEdges(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &mockBlockerRepo{}
	svc.SetBlockerRepository(repo)
	ctx := context.Background()
	dependent := mustSeedTask(t, svc, "Dependent")
	if err := repo.CreateTaskBlocker(ctx, &orchmodels.TaskBlocker{
		TaskID: dependent.ID, BlockerTaskID: "deleted-task-id",
	}); err != nil {
		t.Fatalf("seed dangling edge: %v", err)
	}
	// The reverse direction: some other task that no longer exists once
	// depended on "dependent", so "dependent" would list it under Blocks.
	if err := repo.CreateTaskBlocker(ctx, &orchmodels.TaskBlocker{
		TaskID: "deleted-dependent-id", BlockerTaskID: dependent.ID,
	}); err != nil {
		t.Fatalf("seed dangling dependent edge: %v", err)
	}

	view := svc.BuildDependencyViews(ctx, []*models.Task{dependent})[dependent.ID]
	if view.Blocked {
		t.Errorf("blocked=%v reason=%q; a dangling edge must not block", view.Blocked, view.BlockedReason)
	}
	if len(view.DependsOn) != 0 {
		t.Errorf("depends_on = %+v; a dangling edge must not be reported", view.DependsOn)
	}
	if len(view.Blocks) != 0 {
		t.Errorf("blocks = %+v; a dangling dependent edge must not be reported", view.Blocks)
	}
}

// seedIndexedTask creates a lightweight task directly through the repository,
// bypassing the full CreateTask flow so a large fixture stays fast.
func seedIndexedTask(t *testing.T, svc *Service, id string) {
	t.Helper()
	if err := svc.tasks.CreateTask(context.Background(), &models.Task{
		ID: id, WorkspaceID: "ws-1", Title: id, State: v1.TaskStateCompleted,
	}); err != nil {
		t.Fatalf("seed task %s: %v", id, err)
	}
}

// The predecessor direction is resolved in full so the verdict can account for
// every predecessor, but the displayed list is cut to 512 with the truncation
// flag set, keeping the first entries in edge order.
func TestBuildDependencyViews_DependsOnListTruncatesAt512(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &mockBlockerRepo{}
	svc.SetBlockerRepository(repo)
	ctx := context.Background()
	dependent := mustSeedTask(t, svc, "Dependent")

	const total = maxTaskDependencyCount + 1
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("pred-%04d", i)
		seedIndexedTask(t, svc, id)
		if err := repo.CreateTaskBlocker(ctx, &orchmodels.TaskBlocker{
			TaskID: dependent.ID, BlockerTaskID: id,
		}); err != nil {
			t.Fatalf("seed predecessor edge %s: %v", id, err)
		}
	}

	view := svc.BuildDependencyViews(ctx, []*models.Task{dependent})[dependent.ID]
	if len(view.DependsOn) != maxTaskDependencyCount {
		t.Fatalf("depends_on length = %d, want %d", len(view.DependsOn), maxTaskDependencyCount)
	}
	if !view.DependsOnTruncated {
		t.Error("depends_on_truncated = false, want true")
	}
	if view.BlocksTruncated {
		t.Error("blocks_truncated = true, want false (no dependent edges seeded)")
	}
	for i, ref := range view.DependsOn {
		want := fmt.Sprintf("pred-%04d", i)
		if ref.ID != want {
			t.Fatalf("depends_on[%d] = %s, want %s (first entries in edge order)", i, ref.ID, want)
		}
	}
	// Every predecessor resolves (all completed), so the extra, un-shown
	// predecessor still counts toward the verdict: none of them is pending or
	// failed, so the task should not be blocked despite the truncation.
	if view.Blocked {
		t.Errorf("blocked=%v reason=%q; every predecessor (shown or not) resolved", view.Blocked, view.BlockedReason)
	}

	// The predecessor beyond the displayed limit still participates in the
	// verdict. Changing only that omitted predecessor must make the task block,
	// while the displayed list stays capped and unchanged.
	omittedID := fmt.Sprintf("pred-%04d", total-1)
	for _, tc := range []struct {
		name   string
		state  v1.TaskState
		reason string
	}{
		{name: "pending", state: v1.TaskStateInProgress, reason: BlockedReasonPending},
		{name: "failed", state: v1.TaskStateFailed, reason: BlockedReasonFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setDependencyState(t, svc, omittedID, tc.state)
			got := svc.BuildDependencyViews(ctx, []*models.Task{dependent})[dependent.ID]
			if len(got.DependsOn) != maxTaskDependencyCount {
				t.Fatalf("depends_on length = %d, want %d", len(got.DependsOn), maxTaskDependencyCount)
			}
			if !got.DependsOnTruncated {
				t.Error("depends_on_truncated = false, want true")
			}
			for i, ref := range got.DependsOn {
				if ref.ID != view.DependsOn[i].ID {
					t.Errorf("depends_on[%d] = %s, want %s", i, ref.ID, view.DependsOn[i].ID)
				}
			}
			if !got.Blocked || got.BlockedReason != tc.reason {
				t.Errorf("blocked=%v reason=%q; omitted %s predecessor should block with %q", got.Blocked, got.BlockedReason, tc.state, tc.reason)
			}
		})
	}
}

// The dependent direction is cut to 512 BEFORE resolution: only the first 512
// dependent ids, in edge order, are even looked up.
func TestBuildDependencyViews_BlocksListTruncatesAt512(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &mockBlockerRepo{}
	svc.SetBlockerRepository(repo)
	ctx := context.Background()
	predecessor := mustSeedTask(t, svc, "Predecessor")

	const total = maxTaskDependencyCount + 1
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("dep-%04d", i)
		seedIndexedTask(t, svc, id)
		if err := repo.CreateTaskBlocker(ctx, &orchmodels.TaskBlocker{
			TaskID: id, BlockerTaskID: predecessor.ID,
		}); err != nil {
			t.Fatalf("seed dependent edge %s: %v", id, err)
		}
	}

	view := svc.BuildDependencyViews(ctx, []*models.Task{predecessor})[predecessor.ID]
	if len(view.Blocks) != maxTaskDependencyCount {
		t.Fatalf("blocks length = %d, want %d", len(view.Blocks), maxTaskDependencyCount)
	}
	if !view.BlocksTruncated {
		t.Error("blocks_truncated = false, want true")
	}
	if view.DependsOnTruncated {
		t.Error("depends_on_truncated = true, want false (no predecessor edges seeded)")
	}
	for i, ref := range view.Blocks {
		want := fmt.Sprintf("dep-%04d", i)
		if ref.ID != want {
			t.Fatalf("blocks[%d] = %s, want %s (first entries in edge order)", i, ref.ID, want)
		}
	}
}

// The bounded entry point refuses before the expensive edge-end resolution
// read when a batch's distinct edge-end count would exceed the maximum,
// rather than degrading to the withheld verdict.
func TestBuildDependencyViewsBounded_RefusesAboveFanOutMaximum(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	repo := &mockBlockerRepo{}
	svc.SetBlockerRepository(repo)
	ctx := context.Background()
	dependent := mustSeedTask(t, svc, "Dependent")

	const total = maxDependencyFanOut + 1
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("pred-fanout-%05d", i)
		if err := repo.CreateTaskBlocker(ctx, &orchmodels.TaskBlocker{
			TaskID: dependent.ID, BlockerTaskID: id,
		}); err != nil {
			t.Fatalf("seed predecessor edge %s: %v", id, err)
		}
	}
	// Fail resolution if it is ever reached, proving the refusal happens
	// before edge-end resolution and before any task is serialized.
	svc.tasks = &errTaskRepoOnGetByIDs{TaskRepository: svc.tasks}

	views, err := svc.BuildDependencyViewsBounded(ctx, []*models.Task{dependent})
	if !errors.Is(err, ErrDependencyFanOutExceeded) {
		t.Fatalf("err = %v, want ErrDependencyFanOutExceeded", err)
	}
	if views != nil {
		t.Errorf("views = %+v, want nil on refusal", views)
	}
}

// Under the fan-out maximum, the bounded entry point derives normally.
func TestBuildDependencyViewsBounded_AllowsUnderFanOutMaximum(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	ctx := context.Background()
	a := mustSeedTask(t, svc, "A")
	b := mustSeedTask(t, svc, "B")
	if err := svc.AddDependency(ctx, b.ID, a.ID); err != nil {
		t.Fatalf("AddDependency: %v", err)
	}

	views, err := svc.BuildDependencyViewsBounded(ctx, []*models.Task{b})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	view := views[b.ID]
	if len(view.DependsOn) != 1 || view.DependsOn[0].ID != a.ID {
		t.Errorf("depends_on = %+v; want [%s]", view.DependsOn, a.ID)
	}
}

// An edge mutation must publish the recomputed projection, not a bare
// task.updated: the client treats omitted dependency keys as "unchanged", so a
// bare event leaves every other open board rendering a stale chip and badge.
func TestDependencyEventFieldsCarryTheProjection(t *testing.T) {
	svc, _ := setupOfficeTest(t)
	svc.SetBlockerRepository(&mockBlockerRepo{})
	ctx := context.Background()
	predecessor := mustSeedTask(t, svc, "Predecessor")
	dependent := mustSeedTask(t, svc, "Dependent")
	if err := svc.AddDependency(ctx, dependent.ID, predecessor.ID); err != nil {
		t.Fatalf("AddDependency: %v", err)
	}

	fields := svc.dependencyEventFields(ctx, dependent)
	for _, key := range []string{"blocked", "blocked_reason", "depends_on", "blocks"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("event payload is missing %q; the client would treat it as unchanged", key)
		}
	}
	if fields["blocked"] != true {
		t.Errorf("blocked = %v; want true", fields["blocked"])
	}
	if fields["blocked_reason"] != BlockedReasonPending {
		t.Errorf("blocked_reason = %v; want %q", fields["blocked_reason"], BlockedReasonPending)
	}
	deps, _ := fields["depends_on"].([]DependencyRef)
	if len(deps) != 1 || deps[0].ID != predecessor.ID {
		t.Errorf("depends_on = %+v; want one entry for %s", deps, predecessor.ID)
	}
}

func TestValidateDependencyIDsRejectsOversizedSets(t *testing.T) {
	ids := make([]string, maxTaskDependencyCount+1)
	for index := range ids {
		ids[index] = "dependency"
	}

	err := validateDependencyIDs("task", ids)
	if !errors.Is(err, ErrInvalidDependencySet) {
		t.Fatalf("error = %v, want ErrInvalidDependencySet", err)
	}
}

func TestValidateDependencyIDsRejectsOversizedID(t *testing.T) {
	err := validateDependencyIDs("task", []string{strings.Repeat("x", maxTaskDependencyIDLength+1)})
	if !errors.Is(err, ErrInvalidDependencySet) {
		t.Fatalf("error = %v, want ErrInvalidDependencySet", err)
	}
}
