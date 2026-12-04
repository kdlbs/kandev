package sqlite

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/db/dialect"
)

// ControlTask is one recorded task row of the per-task control read.
// WaitReason names the recorded reason an unfinished, non-running task is not
// executing. It is omitted when the task is finished, running, or when no
// recorded field explains the wait; task and step names are never read.
type ControlTask struct {
	ID           string    `json:"task_id" db:"id"`
	Title        string    `json:"title" db:"title"`
	State        string    `json:"state" db:"state"`
	StepID       string    `json:"step_id" db:"step_id"`
	StageType    string    `json:"stage_type" db:"stage_type"`
	SessionState string    `json:"session_state" db:"session_state"`
	WaitReason   *string   `json:"wait_reason,omitempty" db:"-"`
	UpdatedAt    time.Time `json:"updated_at" db:"updated_at"`
}

// ControlTaskList is the per-task projection behind tasks?view=control.
type ControlTaskList struct {
	Kind        string        `json:"kind"`
	Filter      string        `json:"filter"`
	Total       int           `json:"total"`
	Truncated   bool          `json:"truncated"`
	GeneratedAt time.Time     `json:"generated_at"`
	Tasks       []ControlTask `json:"tasks"`
}

const controlPrimaryState = `COALESCE((SELECT s.state FROM task_sessions s WHERE s.id=` + controlPrimarySession + `),'')`

// controlWaitReasonSQL derives the reason from recorded task, primary session,
// tree hold, WIP queue and queued-message rows, first match wins:
// failed, hold, approval, blocked, wip_queue, waiting_input, queued_messages.
// An empty string means finished, running, or no recorded reason.
const controlWaitReasonSQL = `CASE
 WHEN COALESCE(t.state,'') IN ('COMPLETED','CANCELLED') THEN ''
 WHEN ` + controlPrimaryState + `='RUNNING' OR EXISTS (SELECT 1 FROM task_sessions r WHERE r.task_id=t.id AND r.state='RUNNING') THEN ''
 WHEN ` + controlPrimaryState + `='FAILED' THEN 'failed'
 WHEN COALESCE(w.stage_type,'')='hold' OR EXISTS (SELECT 1 FROM office_task_tree_hold_members m JOIN office_task_tree_holds h ON h.id=m.hold_id
   WHERE m.task_id=t.id AND h.workspace_id=t.workspace_id AND h.released_at IS NULL) THEN 'hold'
 WHEN COALESCE(w.stage_type,'')='approval' THEN 'approval'
 WHEN COALESCE(t.state,'')='BLOCKED' THEN 'blocked'
 WHEN ` + controlWipQueued + ` THEN 'wip_queue'
 WHEN ` + controlPrimaryState + `='WAITING_FOR_INPUT' THEN 'waiting_input'
 WHEN EXISTS (SELECT 1 FROM queued_messages q WHERE q.task_id=t.id) THEN 'queued_messages'
 ELSE '' END`

// ListControlTasks lists unarchived visible tasks, newest first. filter is
// "all" or "waiting" (only tasks with a recorded wait reason). The count and
// the page are separate reads on the read pool, anchored by generatedAt.
func (r *Repository) ListControlTasks(ctx context.Context, wsID, filter string, limit int, now time.Time) (*ControlTaskList, error) {
	inner := `SELECT t.id,COALESCE(t.title,'') AS title,COALESCE(t.state,'') AS state,COALESCE(w.id,'') AS step_id,
	 COALESCE(w.stage_type,'') AS stage_type,` + controlPrimaryState + ` AS session_state,t.updated_at,
	 ` + controlWaitReasonSQL + ` AS reason` + controlTaskFrom + `WHERE ` + controlTaskScope +
		` AND t.archived_at IS NULL AND ` + dialect.ExcludeConfigModePredicate(r.ro.DriverName(), "t.metadata")
	where := ""
	if filter == "waiting" {
		where = " WHERE x.reason<>''"
	}
	out := &ControlTaskList{Kind: "tasks", Filter: filter, GeneratedAt: now, Tasks: []ControlTask{}}
	if err := r.ro.GetContext(ctx, &out.Total, r.ro.Rebind("SELECT COUNT(*) FROM ("+inner+") x"+where), wsID); err != nil {
		return nil, err
	}
	rows := []struct {
		ControlTask
		Reason string `db:"reason"`
	}{}
	query := "SELECT * FROM (" + inner + ") x" + where + " ORDER BY x.updated_at DESC,x.id DESC LIMIT ?"
	if err := r.ro.SelectContext(ctx, &rows, r.ro.Rebind(query), wsID, limit); err != nil {
		return nil, err
	}
	for _, row := range rows {
		task := row.ControlTask
		if row.Reason != "" {
			reason := row.Reason
			task.WaitReason = &reason
		}
		out.Tasks = append(out.Tasks, task)
	}
	out.Truncated = out.Total > len(out.Tasks)
	return out, nil
}
