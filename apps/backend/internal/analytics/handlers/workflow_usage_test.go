package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/analytics/dto"
	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/auth/authn"
	dbutil "github.com/kandev/kandev/internal/db"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/stepusage"
)

type workflowStatsFixture struct {
	t     *testing.T
	db    *sqlx.DB
	tasks *tasksqlite.Repository
	stats *analyticssqlite.Repository
	now   time.Time
	moves int
}

func newWorkflowStatsFixture(t *testing.T) *workflowStatsFixture {
	t.Helper()
	conn, err := dbutil.OpenSQLite(filepath.Join(t.TempDir(), "workflow-stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	db := sqlx.NewDb(conn, "sqlite3")
	t.Cleanup(func() { _ = db.Close() })
	tasks, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := analyticssqlite.NewWithDB(db, db)
	if err != nil {
		t.Fatal(err)
	}
	stats.SetStepUsageSource(tasksqlite.OpenStepUsageSnapshot)
	f := &workflowStatsFixture{t: t, db: db, tasks: tasks, stats: stats, now: time.Now().UTC()}
	f.workflow(wsA, "wf-a", "Feature", "step-a", "Implement")
	f.workflow(wsB, "wf-b", "Foreign flow", "step-b", "Secret step")
	return f
}

func (f *workflowStatsFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(f.db.Rebind(query), args...); err != nil {
		f.t.Fatalf("exec %q: %v", query, err)
	}
}

func (f *workflowStatsFixture) workflow(workspace, workflow, name, step, stepName string) {
	f.exec(`INSERT INTO workspaces (id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		workspace, workspace, f.now, f.now)
	f.exec(`INSERT INTO workflows (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		workflow, workspace, name, f.now, f.now)
	f.exec(`INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES (?, ?, ?, 0)`, step, workflow, stepName)
}

func (f *workflowStatsFixture) task(id, workspace, title string) {
	started := f.now.Add(-48 * time.Hour)
	f.exec(`INSERT INTO tasks (id, workspace_id, workflow_id, title, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'IN_PROGRESS', ?, ?)`, id, workspace, "wf-a", title, started, started)
	f.exec(`INSERT INTO task_sessions (id, task_id, state, started_at, updated_at) VALUES (?, ?, 'COMPLETED', ?, ?)`,
		"s-"+id, id, started, started)
}

// work moves the task into a step recorded in workspace and spends cost there.
func (f *workflowStatsFixture) work(task, workspace, workflow, step, stepName, model string, cost int) {
	// Each stay lasts an hour, so the work of one step never overlaps another.
	at := f.now.Add(-24*time.Hour + time.Duration(f.moves)*time.Hour)
	f.moves++
	f.exec(`INSERT INTO task_step_transitions (task_id, to_workflow_id, to_workflow_step_id, trigger, actor_kind,
		contract_version, to_workspace_id, to_workflow_name, to_workflow_step_name, occurred_at)
		VALUES (?, ?, ?, 'manual', 'user', 1, ?, 'snapshot', ?, ?)`, task, workflow, step, workspace, stepName, at)
	var visit int64
	if err := f.db.Get(&visit, `SELECT MAX(id) FROM task_step_transitions`); err != nil {
		f.t.Fatal(err)
	}
	turn := fmt.Sprintf("t-%d", visit)
	f.exec(`INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, completed_at, metadata,
		created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, turn, "s-"+task, task, at, at.Add(time.Minute),
		fmt.Sprintf(`{"workflow_step_id_at_start":%q,"workflow_step_transition_id_at_start":%d}`, step, visit), at, at)
	f.exec(`INSERT INTO task_usage_events (usage_event_id, task_id, session_id, turn_id, agent_type, model,
		provider, tokens_in, tokens_total, cost_subcents, cost_source, contract_version, workflow_step_id,
		workflow_transition_id, occurred_at, created_at)
		VALUES (?, ?, ?, ?, 'mock', ?, 'mock', 10, 10, ?, 'actual', 1, ?, ?, ?, ?)`,
		"e-"+turn, task, "s-"+task, turn, model, cost, step, visit, at, at)
}

func (f *workflowStatsFixture) get(user, path string) (int, string) {
	f.t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, *memberIdentity(user))
		c.Next()
	})
	RegisterStatsRoutes(router, f.stats, newOwnerAuthorizer(), authzTestLogger(f.t), false)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder.Code, recorder.Body.String()
}

func decodeStats[T any](f *workflowStatsFixture, user, path string) (T, string) {
	f.t.Helper()
	var out T
	code, body := f.get(user, path)
	if code != http.StatusOK {
		f.t.Fatalf("%s: status %d body %s", path, code, body)
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		f.t.Fatal(err)
	}
	return out, body
}

const (
	statsA = "/api/v1/workspaces/" + wsA + "/stats/workflows"
	statsB = "/api/v1/workspaces/" + wsB + "/stats/workflows"
)

func TestWorkflowUsageStatsIsolation(t *testing.T) {
	f := newWorkflowStatsFixture(t)
	// A transferred task worked in the other workspace before it moved here.
	f.task("moved", wsA, "Moved task")
	f.work("moved", wsB, "wf-b", "step-b", "Secret step", "model", 300)
	f.work("moved", wsA, "wf-a", "step-a", "Implement", "model", 200)
	f.task("foreign", wsB, "Foreign task")
	f.work("foreign", wsB, "wf-b", "step-b", "Secret step", "foreign-model", 900)
	// Both workflows are deleted; only local names may survive.
	f.exec(`DELETE FROM workflow_steps`)
	f.exec(`DELETE FROM workflows WHERE id = 'wf-b'`)

	report, body := decodeStats[dto.WorkflowUsageReportDTO](f, "user-a", statsA)
	tasks, taskBody := decodeStats[dto.WorkflowUsageTaskPageDTO](f, "user-a", statsA+"/steps/other/tasks")
	for _, leak := range []string{"Secret step", "Foreign", "wf-b", "step-b", "foreign"} {
		if strings.Contains(body+taskBody, leak) {
			t.Fatalf("response leaks %q: %s %s", leak, body, taskBody)
		}
	}
	if len(report.Steps) != 2 || report.Steps[0].Name != "Implement" || !report.Steps[1].Other ||
		report.Steps[1].Measure.Usage.Cost.Subcents != "300" {
		t.Fatalf("steps = %s", body)
	}
	if tasks.Total != 1 || tasks.Tasks[0].TaskID != "moved" || tasks.Tasks[0].Measure.Usage.Cost.Subcents != "300" {
		t.Fatalf("other tasks = %s", taskBody)
	}
	for _, path := range []string{statsB, statsB + "/steps/step-b/tasks"} {
		if code, body := f.get("user-a", path); code != http.StatusNotFound || body != notFoundBody {
			t.Fatalf("%s: status %d body %s", path, code, body)
		}
	}
}

func TestWorkflowUsageStatsFilterScope(t *testing.T) {
	f := newWorkflowStatsFixture(t)
	f.exec(`INSERT INTO workflow_steps (id, workflow_id, name, position) VALUES ('review', 'wf-a', 'Review', 1)`)
	for _, id := range []string{"one", "two", "three"} {
		f.task(id, wsA, "Task "+id)
		f.work(id, wsA, "wf-a", "step-a", "Implement", "wanted", 20000)
		f.work(id, wsA, "wf-a", "review", "Review", "unwanted", 30000)
	}

	report, body := decodeStats[dto.WorkflowUsageReportDTO](f, "user-a", statsA+"?model=wanted&range=month")
	if len(report.Steps) != 1 || report.Steps[0].Measure.Usage.Cost.Subcents != "60000" ||
		report.Steps[0].MedianMs == nil || *report.Steps[0].MedianMs != time.Minute.Milliseconds() {
		t.Fatalf("report = %s", body)
	}
	for _, removed := range []string{"elapsed", "waiting", "segments", "filtered"} {
		if strings.Contains(body, removed) {
			t.Fatalf("response still has %q: %s", removed, body)
		}
	}
	if strings.Join(report.Options.Models, ",") != "unwanted,wanted" {
		t.Fatalf("models = %v", report.Options.Models)
	}
	sum, offset := 0, 0
	for page := 0; page < 2; page++ {
		path := fmt.Sprintf("%s/steps/step-a/tasks?model=wanted&limit=2&offset=%d", statsA, offset)
		tasks, body := decodeStats[dto.WorkflowUsageTaskPageDTO](f, "user-a", path)
		for _, task := range tasks.Tasks {
			if task.Measure.Usage.Cost.Subcents != "20000" {
				t.Fatalf("task row = %s", body)
			}
			sum += 20000
		}
		if tasks.NextOffset != nil {
			offset = *tasks.NextOffset
		}
	}
	if sum != 60000 {
		t.Fatalf("pages sum to %d", sum)
	}
	// The task breakdown is never filtered.
	evidence, err := f.tasks.ReadTaskStepUsage(context.Background(), "one", "", f.now)
	if err != nil {
		t.Fatal(err)
	}
	if total := stepusage.Build(evidence.Input, stepusage.Options{}).Totals.Usage.CostSum; total != 50000 {
		t.Fatalf("breakdown = %d", total)
	}
}
