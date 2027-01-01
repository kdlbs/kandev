package service

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	blockedPullFeeder = "step-todo"
	blockedPullTarget = "step-build"
	blockedPullDone   = "step-done"
)

// blockedPullFixture is a board whose "build" step pulls from "todo", backed by
// the real task and dependency repositories.
type blockedPullFixture struct {
	ctx      context.Context
	svc      *Service
	repo     *sqliterepo.Repository
	blockers *officesqlite.Repository
	target   *wfmodels.WorkflowStep
}

func newBlockedPullFixture(t *testing.T, wipLimit int) *blockedPullFixture {
	t.Helper()
	ctx := context.Background()
	svc, database := createOfficeIntegrationServiceWithDB(t)
	repo, ok := svc.tasks.(*sqliterepo.Repository)
	if !ok {
		t.Fatalf("task repository type = %T", svc.tasks)
	}
	blockers, err := officesqlite.NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("office repository: %v", err)
	}
	svc.SetBlockerRepository(blockers)
	seedMoveWorkflows(t, ctx, repo)
	target := &wfmodels.WorkflowStep{
		ID: blockedPullTarget, WorkflowID: "wf-source", Name: "Build", Position: 1,
		WIPLimit: wipLimit, PullFromStepID: blockedPullFeeder,
	}
	svc.SetWorkflowStepGetter(&fakeWorkflowStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		blockedPullFeeder: {ID: blockedPullFeeder, WorkflowID: "wf-source", Name: "Todo", Position: 0},
		blockedPullTarget: target,
		blockedPullDone:   {ID: blockedPullDone, WorkflowID: "wf-source", Name: "Done", Position: 2},
	}})
	return &blockedPullFixture{ctx: ctx, svc: svc, repo: repo, blockers: blockers, target: target}
}

func (f *blockedPullFixture) addTask(t *testing.T, id, stepID string, position int, state v1.TaskState, dependsOn ...string) {
	t.Helper()
	must(t, f.repo.CreateTask(f.ctx, &models.Task{
		ID: id, WorkspaceID: "ws-1", WorkflowID: "wf-source", WorkflowStepID: stepID,
		Title: id, State: state, WIPAdmitted: true,
	}))
	setMoveTaskOrder(t, f.ctx, f.repo, id, position, "medium")
	f.block(t, id, dependsOn...)
}

func (f *blockedPullFixture) addQueuedTask(t *testing.T, id string, position int, dependsOn ...string) {
	t.Helper()
	queuedAt := time.Now().UTC()
	must(t, f.repo.CreateTask(f.ctx, &models.Task{
		ID: id, WorkspaceID: "ws-1", WorkflowID: "wf-source", WorkflowStepID: blockedPullTarget,
		Title: id, State: v1.TaskStateTODO,
		QueuedForStepID: blockedPullTarget, QueuedAt: &queuedAt,
	}))
	setMoveTaskOrder(t, f.ctx, f.repo, id, position, "medium")
	f.block(t, id, dependsOn...)
}

func (f *blockedPullFixture) block(t *testing.T, id string, dependsOn ...string) {
	t.Helper()
	for _, predecessor := range dependsOn {
		must(t, f.svc.createBlockerEdge(f.ctx, id, predecessor))
	}
}

func (f *blockedPullFixture) setState(t *testing.T, id string, state v1.TaskState) {
	t.Helper()
	must(t, f.repo.UpdateTaskState(f.ctx, id, state))
}

func (f *blockedPullFixture) pull() {
	f.svc.ReconcileVacatedStep(f.ctx, blockedPullTarget)
}

// admitted returns the sorted IDs of tasks holding a slot in the target step.
func (f *blockedPullFixture) admitted(t *testing.T) []string {
	t.Helper()
	tasks, err := f.repo.ListTasksByWorkflowStep(f.ctx, blockedPullTarget)
	must(t, err)
	ids := []string{}
	for _, task := range tasks {
		if task.WIPAdmitted {
			ids = append(ids, task.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

func (f *blockedPullFixture) requireAdmitted(t *testing.T, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := f.admitted(t); !slices.Equal(got, want) {
		t.Fatalf("admitted tasks = %v, want %v", got, want)
	}
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12
func TestPullSkipsFeederTaskWithUnresolvedDependency(t *testing.T) {
	f := newBlockedPullFixture(t, 2)
	f.addTask(t, "predecessor", blockedPullDone, 0, v1.TaskStateTODO)
	f.addTask(t, "blocked", blockedPullFeeder, 0, v1.TaskStateTODO, "predecessor")
	f.addTask(t, "ready", blockedPullFeeder, 1, v1.TaskStateTODO)

	f.pull()

	f.requireAdmitted(t, "ready")
	blocked, err := f.repo.GetTask(f.ctx, "blocked")
	must(t, err)
	if blocked.WorkflowStepID != blockedPullFeeder || blocked.Position != 0 {
		t.Fatalf("blocked task = step %q position %d, want its place in the feeder", blocked.WorkflowStepID, blocked.Position)
	}
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12
func TestPullSkipsSameStepQueuedTaskWithUnresolvedDependency(t *testing.T) {
	f := newBlockedPullFixture(t, 1)
	f.addTask(t, "predecessor", blockedPullDone, 0, v1.TaskStateTODO)
	f.addQueuedTask(t, "blocked", 0, "predecessor")
	f.addQueuedTask(t, "ready", 1)

	f.pull()

	f.requireAdmitted(t, "ready")
	blocked, err := f.repo.GetTask(f.ctx, "blocked")
	must(t, err)
	if blocked.QueuedForStepID != blockedPullTarget || blocked.QueuedAt == nil || blocked.Position != 0 {
		t.Fatalf("blocked task = %+v, want its queue marker and position kept", blocked)
	}
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.12
func TestPullKeepsOrderOfSkippedTasks(t *testing.T) {
	f := newBlockedPullFixture(t, 1)
	f.addTask(t, "predecessor", blockedPullDone, 0, v1.TaskStateTODO)
	f.addTask(t, "blocked-first", blockedPullFeeder, 0, v1.TaskStateTODO, "predecessor")
	f.addTask(t, "blocked-second", blockedPullFeeder, 1, v1.TaskStateTODO, "predecessor")
	f.addTask(t, "ready", blockedPullFeeder, 2, v1.TaskStateTODO)
	f.pull()
	f.requireAdmitted(t, "ready")

	f.setState(t, "predecessor", v1.TaskStateCompleted)
	for _, want := range []string{"blocked-first", "blocked-second"} {
		_, err := f.svc.MoveTask(f.ctx, f.admitted(t)[0], "wf-source", blockedPullDone, 0)
		must(t, err)
		f.requireAdmitted(t, want)
	}
}

func TestPullIntoUnlimitedStepAdmitsBlockedTasks(t *testing.T) {
	f := newBlockedPullFixture(t, 1)
	f.addTask(t, "predecessor", blockedPullDone, 0, v1.TaskStateTODO)
	f.addQueuedTask(t, "blocked", 0, "predecessor")
	f.pull()
	f.requireAdmitted(t)

	f.target.WIPLimit = 0
	f.addTask(t, "ready", blockedPullFeeder, 1, v1.TaskStateTODO)
	f.pull()

	f.requireAdmitted(t, "blocked", "ready")
	blocked, err := f.repo.GetTask(f.ctx, "blocked")
	must(t, err)
	if blocked.WorkflowStepID != blockedPullTarget {
		t.Fatalf("blocked task step = %q, want the unlimited destination", blocked.WorkflowStepID)
	}
}

func TestAtomicPromotionRejectsDependencyAddedAfterPullSnapshot(t *testing.T) {
	f := newBlockedPullFixture(t, 1)
	f.addTask(t, "predecessor", blockedPullDone, 0, v1.TaskStateTODO)
	f.addTask(t, "candidate", blockedPullFeeder, 0, v1.TaskStateTODO)
	blocked, err := f.svc.ListBlockedPullCandidates(f.ctx, f.target)
	must(t, err)
	if len(blocked) != 0 {
		t.Fatalf("blocked pull snapshot = %v, want empty before dependency is added", blocked)
	}
	f.block(t, "candidate", "predecessor")
	candidate, err := f.repo.GetTask(f.ctx, "candidate")
	must(t, err)
	candidate.WorkflowStepID = blockedPullTarget
	candidate.WIPAdmitted = true
	if candidate.Metadata == nil {
		candidate.Metadata = make(map[string]interface{})
	}
	candidate.Metadata[models.MetaKeyQueuePromotionPending] = map[string]interface{}{"from_step_id": blockedPullFeeder}

	claimed, err := f.repo.PromoteQueuedTaskIfWorkflowStepHasCapacityAndDependenciesResolved(
		f.ctx, candidate, blockedPullFeeder, blockedPullTarget, 1)
	must(t, err)
	if claimed {
		t.Fatal("promotion claimed a task after a dependency was added")
	}
	stored, err := f.repo.GetTask(f.ctx, "candidate")
	must(t, err)
	if stored.WorkflowStepID != blockedPullFeeder {
		t.Fatalf("candidate step = %q, want it to remain in the feeder", stored.WorkflowStepID)
	}
}

// @covers AC-TASKS-WIP-LIMIT-PULL-SYSTEM-001.14
func TestManualMoveOfBlockedTaskIsAdmitted(t *testing.T) {
	f := newBlockedPullFixture(t, 1)
	f.addTask(t, "predecessor", blockedPullDone, 0, v1.TaskStateTODO)
	f.addTask(t, "blocked", blockedPullFeeder, 0, v1.TaskStateTODO, "predecessor")

	_, err := f.svc.MoveTask(f.ctx, "blocked", "wf-source", blockedPullTarget, 0)
	must(t, err)

	f.requireAdmitted(t, "blocked")
}

// Deleting a predecessor or removing its edge is not success, so neither one
// admits the dependent. The next pull treats it like any other ready task.
func TestTaskThatLostItsDependencyIsAdmittedByTheNextPull(t *testing.T) {
	tests := map[string]func(*blockedPullFixture) error{
		"edge removed": func(f *blockedPullFixture) error {
			return f.svc.RemoveDependency(f.ctx, "dependent", "predecessor")
		},
		"predecessor deleted": func(f *blockedPullFixture) error {
			return f.svc.DeleteTask(f.ctx, "predecessor")
		},
	}
	for name, unblock := range tests {
		t.Run(name, func(t *testing.T) {
			f := newBlockedPullFixture(t, 1)
			f.addTask(t, "predecessor", blockedPullDone, 0, v1.TaskStateTODO)
			f.addTask(t, "dependent", blockedPullFeeder, 0, v1.TaskStateTODO, "predecessor")
			f.pull()
			f.requireAdmitted(t)

			must(t, unblock(f))
			f.requireAdmitted(t)

			f.pull()
			f.requireAdmitted(t, "dependent")
		})
	}
}

// failingBlockedTaskRepo cannot say which tasks are blocked.
type failingBlockedTaskRepo struct {
	*officesqlite.Repository
}

func (failingBlockedTaskRepo) ListBlockedTaskIDsInSteps(context.Context, []string) ([]string, error) {
	return nil, errors.New("dependency store unavailable")
}

func TestPullAdmitsNothingWhenDependenciesCannotBeRead(t *testing.T) {
	f := newBlockedPullFixture(t, 1)
	f.addTask(t, "candidate", blockedPullFeeder, 0, v1.TaskStateTODO)
	f.svc.SetBlockerRepository(failingBlockedTaskRepo{f.blockers})

	f.pull()

	f.requireAdmitted(t)
}
