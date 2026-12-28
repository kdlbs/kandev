package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/analytics/models"
	dbutil "github.com/kandev/kandev/internal/db"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/stepusage"
)

type workflowUsageFixture struct {
	t    *testing.T
	db   *sqlx.DB
	repo *Repository
	now  time.Time
}

func newWorkflowUsageFixture(t *testing.T, db *sqlx.DB) *workflowUsageFixture {
	t.Helper()
	if _, err := tasksqlite.NewWithDB(db, db, nil); err != nil {
		t.Fatalf("task schema: %v", err)
	}
	repo, err := NewWithDB(db, db)
	if err != nil {
		t.Fatalf("analytics repository: %v", err)
	}
	repo.SetStepUsageSource(tasksqlite.OpenStepUsageSnapshot)
	f := &workflowUsageFixture{t: t, db: db, repo: repo, now: time.Now().UTC().Truncate(time.Second)}
	f.exec(`INSERT INTO workspaces (id, name, created_at, updated_at) VALUES ('ws', 'W', ?, ?)`, f.now, f.now)
	f.exec(`INSERT INTO workflows (id, workspace_id, name, created_at, updated_at) VALUES ('wf', 'ws', 'Feature', ?, ?)`,
		f.now, f.now)
	f.exec(`INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES ('impl', 'wf', 'Implement', 0),
		('review', 'wf', 'Review', 1)`)
	return f
}

func openWorkflowUsageSQLite(t *testing.T) *sqlx.DB {
	t.Helper()
	conn, err := dbutil.OpenSQLite(filepath.Join(t.TempDir(), "workflow-usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func (f *workflowUsageFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(f.db.Rebind(query), args...); err != nil {
		f.t.Fatalf("exec %q: %v", query, err)
	}
}

func (f *workflowUsageFixture) daysAgo(days int) time.Time {
	return f.now.AddDate(0, 0, -days)
}

func (f *workflowUsageFixture) task(id, state string, ephemeral int) {
	f.exec(`INSERT INTO tasks (id, workspace_id, workflow_id, workflow_step_id, title, state, is_ephemeral,
		created_at, updated_at) VALUES (?, 'ws', 'wf', 'impl', ?, ?, ?, ?, ?)`,
		id, "Title "+id, state, ephemeral, f.daysAgo(100), f.daysAgo(100))
	f.exec(`INSERT INTO task_sessions (id, task_id, agent_profile_id, state, started_at, updated_at)
		VALUES (?, ?, 'profile', 'COMPLETED', ?, ?)`, "s-"+id, id, f.daysAgo(100), f.daysAgo(100))
}

func (f *workflowUsageFixture) move(task, step string, at time.Time) {
	f.exec(`INSERT INTO task_step_transitions (task_id, to_workflow_id, to_workflow_step_id, trigger, actor_kind,
		contract_version, to_workspace_id, to_workflow_name, to_workflow_step_name, occurred_at)
		VALUES (?, 'wf', ?, 'manual', 'user', 1, 'ws', 'Feature', ?, ?)`, task, step, step, at)
}

// turn records a one minute turn with one priced event, owned by the step's
// latest visit at that time.
func (f *workflowUsageFixture) turn(task, step, id string, at time.Time, cost int) {
	var visit int64
	if err := f.db.Get(&visit, f.db.Rebind(`SELECT id FROM task_step_transitions
		WHERE task_id = ? AND to_workflow_step_id = ? AND occurred_at <= ? ORDER BY id DESC LIMIT 1`),
		task, step, at); err != nil {
		f.t.Fatalf("visit of %s: %v", id, err)
	}
	stamp := fmt.Sprintf(`{"workflow_step_id_at_start":%q,"workflow_step_transition_id_at_start":%d}`, step, visit)
	f.exec(`INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, completed_at, metadata,
		created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, "s-"+task, task, at, at.Add(time.Minute), stamp, at, at)
	f.exec(`INSERT INTO task_usage_events (usage_event_id, task_id, session_id, turn_id, agent_type, model,
		provider, tokens_in, tokens_total, cost_subcents, cost_source, contract_version, workflow_step_id,
		workflow_transition_id, occurred_at, created_at)
		VALUES (?, ?, ?, ?, 'mock', 'model', 'mock', 10, 10, ?, 'actual', 1, ?, ?, ?, ?)`,
		"e-"+id, task, "s-"+task, id, cost, step, visit, at, at)
}

func (f *workflowUsageFixture) report(edit func(*models.WorkflowUsageQuery)) *models.WorkflowUsage {
	f.t.Helper()
	query := models.WorkflowUsageQuery{
		WorkspaceID: "ws", Now: f.now,
		Scope: stepusage.Scope{Options: stepusage.Options{
			Window: stepusage.Window{From: f.daysAgo(30), To: f.now},
		}},
	}
	if edit != nil {
		edit(&query)
	}
	report, err := f.repo.GetWorkflowUsage(context.Background(), query)
	if err != nil {
		f.t.Fatalf("GetWorkflowUsage: %v", err)
	}
	return report
}

func TestWorkflowUsageRangeSelection(t *testing.T) {
	testWorkflowUsageRangeSelection(t, openWorkflowUsageSQLite(t))
}

func testWorkflowUsageRangeSelection(t *testing.T, db *sqlx.DB) {
	f := newWorkflowUsageFixture(t, db)

	// Only waits in Review through the range, so it is not read.
	f.task("waiting", "REVIEW", 0)
	f.move("waiting", "review", f.daysAgo(40))

	// One turn that started before the range and ends in it.
	f.task("crossing", "IN_PROGRESS", 0)
	f.move("crossing", "review", f.daysAgo(40))
	f.turn("crossing", "review", "crossing-turn", f.daysAgo(31), 5)
	f.exec(`UPDATE task_session_turns SET completed_at = ? WHERE id = 'crossing-turn'`, f.daysAgo(30).Add(time.Hour))

	// One turn that started before the range and still runs.
	f.task("running", "IN_PROGRESS", 0)
	f.move("running", "review", f.daysAgo(40))
	f.turn("running", "review", "running-turn", f.daysAgo(31), 5)
	f.exec(`UPDATE task_session_turns SET completed_at = NULL WHERE id = 'running-turn'`)
	f.exec(`UPDATE task_sessions SET state = 'RUNNING' WHERE id = 's-running'`)

	// 240 visits in range; the only work is older than the newest 200 visits.
	f.task("long", "IN_PROGRESS", 0)
	steps := []string{"impl", "review"}
	for i := range 240 {
		f.move("long", steps[i%2], f.daysAgo(10).Add(time.Duration(i)*time.Minute))
	}
	f.turn("long", "impl", "long-turn", f.daysAgo(10).Add(10*time.Minute), 700)

	// Returns to Implement; the first visit is before the range.
	f.task("returned", "IN_PROGRESS", 0)
	f.move("returned", "impl", f.daysAgo(60))
	f.move("returned", "review", f.daysAgo(50))
	f.move("returned", "impl", f.daysAgo(5))

	// Neither closed work before the range nor ephemeral tasks are selected.
	f.task("old", "COMPLETED", 0)
	f.move("old", "impl", f.daysAgo(60))
	f.exec(`INSERT INTO task_closure_events (task_id, kind, occurred_at) VALUES ('old', 'completed', ?)`, f.daysAgo(50))
	f.task("undated", "COMPLETED", 0)
	f.move("undated", "impl", f.daysAgo(60))
	f.task("ephemeral", "IN_PROGRESS", 1)
	f.move("ephemeral", "impl", f.daysAgo(3))

	report := f.report(func(q *models.WorkflowUsageQuery) { q.Scope.TaskStep = "review" })
	got := report.Aggregate
	if got.Tasks != 4 || got.ReturnTasks != 2 || report.ExcludedCompleted != 1 {
		t.Fatalf("tasks = %d returns = %d excluded = %d", got.Tasks, got.ReturnTasks, report.ExcludedCompleted)
	}
	agentTime := map[string]int64{}
	for _, row := range got.TaskRows {
		agentTime[row.ID] = row.Measure.AgentTime.Value
	}
	if _, read := agentTime["waiting"]; read || agentTime["crossing"] != time.Hour.Milliseconds() ||
		agentTime["running"] != (30*24*time.Hour).Milliseconds() {
		t.Fatalf("agent time by task = %v", agentTime)
	}
	impl := got.Steps[0]
	if impl.Step.Key != "impl" || impl.Visits != 121 || impl.Measure.Turns != 1 || impl.Measure.Usage.CostSum != 700 {
		t.Fatalf("implement = %+v", impl)
	}
	// Return spend: the long task's turn is in its sixth Implement visit.
	if got.Repeat.CostSum != 700 {
		t.Fatalf("repeat = %+v", got.Repeat)
	}

	other := f.report(func(q *models.WorkflowUsageQuery) { q.RepositoryID = "none" })
	if other.Aggregate.Tasks != 0 || other.Aggregate.Workflows["wf"] != "Feature" {
		t.Fatalf("repository filter = %+v", other.Aggregate)
	}
}

// One task that does not reconcile is left out and counted, not fatal.
func TestWorkflowUsageUnreconciledTask(t *testing.T) {
	f := newWorkflowUsageFixture(t, openWorkflowUsageSQLite(t))
	for _, id := range []string{"good", "bad"} {
		f.task(id, "IN_PROGRESS", 0)
		f.move(id, "impl", f.daysAgo(5))
		f.turn(id, "impl", id+"-turn", f.daysAgo(4), 100)
	}
	f.repo.SetStepUsageSource(func(
		ctx context.Context, tx *sqlx.Tx, workspaceID string, now time.Time,
	) (func(context.Context, []string) (map[string]*stepusage.Evidence, error), error) {
		read, err := tasksqlite.OpenStepUsageSnapshot(ctx, tx, workspaceID, now)
		return func(ctx context.Context, ids []string) (map[string]*stepusage.Evidence, error) {
			found, err := read(ctx, ids)
			if evidence := found["bad"]; evidence != nil {
				evidence.Ledger.Tokens++
			}
			return found, err
		}, err
	})

	report := f.report(nil)
	if report.UnreconciledTasks != 1 || report.Aggregate.Tasks != 1 || report.Aggregate.Totals.Usage.CostSum != 100 {
		t.Fatalf("unreconciled = %d aggregate = %+v", report.UnreconciledTasks, report.Aggregate)
	}
}
