package sqlite

import (
	"context"
	"strings"
	"time"
)

const recentActivityPageSize = 20

type WorkspaceActivityCursor struct {
	AsOf time.Time `json:"as_of"`
	At   time.Time `json:"at"`
	ID   string    `json:"id"`
}

type WorkspaceActivityEvent struct {
	ID         string    `json:"id" db:"id"`
	Kind       string    `json:"kind" db:"kind"`
	TaskID     string    `json:"task_id,omitempty" db:"task_id"`
	SessionID  string    `json:"session_id,omitempty" db:"session_id"`
	Title      string    `json:"title,omitempty" db:"title"`
	OccurredAt time.Time `json:"occurred_at" db:"occurred_at"`
}

type WorkspaceActivityPage struct {
	Events     []WorkspaceActivityEvent `json:"events"`
	NextCursor *WorkspaceActivityCursor `json:"next_cursor,omitempty"`
}

type workspaceActivitySource struct {
	fields, from, workspace, timestamp string
}

func workspaceActivitySources() []workspaceActivitySource {
	return []workspaceActivitySource{
		{"'task:'||t.id AS id,'task_created' AS kind,t.id AS task_id,'' AS session_id,COALESCE(t.title,'') AS title", "tasks t", controlTaskScope, "t.created_at"},
		{"'move:'||CAST(x.id AS TEXT),CASE WHEN COALESCE(w.complete_task_on_enter,0)=1 THEN 'task_completed' ELSE 'task_moved' END,t.id,COALESCE(s.id,''),COALESCE(t.title,'')", "task_step_transitions x JOIN tasks t ON t.id=x.task_id LEFT JOIN workflow_steps w ON w.id=x.to_workflow_step_id LEFT JOIN task_sessions s ON s.id=x.session_id AND s.task_id=t.id", controlTaskScope, "x.occurred_at"},
		{"'start:'||s.id,'session_started',t.id,s.id,COALESCE(t.title,'')", "task_sessions s JOIN tasks t ON t.id=s.task_id", controlTaskScope, "s.started_at"},
		{"'finish:'||s.id,'session_finished',t.id,s.id,COALESCE(t.title,'')", "task_sessions s JOIN tasks t ON t.id=s.task_id", controlTaskScope, "s.completed_at"},
		{"'office:'||a.id,'office_activity',COALESCE(t.id,''),COALESCE(s.id,''),COALESCE(t.title,'')", "office_activity_log a LEFT JOIN tasks t ON t.id=a.target_id AND a.target_type='task' AND t.workspace_id=a.workspace_id AND " + controlTaskVisibility + " LEFT JOIN task_sessions s ON s.id=a.session_id AND s.task_id=t.id", "a.workspace_id=?", "a.created_at"},
		{"'automation:'||r.id,'automation_run',COALESCE(t.id,''),COALESCE(s.id,''),COALESCE(r.display_title,'')", "automation_runs r JOIN automations a ON a.id=r.automation_id LEFT JOIN tasks t ON t.id=r.task_id AND t.workspace_id=a.workspace_id AND t.is_ephemeral=0 LEFT JOIN task_sessions s ON s.id=r.session_id AND s.task_id=t.id", "a.workspace_id=?", "r.created_at"},
	}
}

// ReadWorkspaceActivity projects recorded events for a single authorized workspace.
func (r *Repository) ReadWorkspaceActivity(ctx context.Context, wsID string, cursor WorkspaceActivityCursor) (*WorkspaceActivityPage, error) {
	since := cursor.AsOf.Add(-24 * time.Hour)
	parts := make([]string, 0, 6)
	args := make([]any, 0, 22)
	for _, source := range workspaceActivitySources() {
		parts = append(parts, "SELECT "+source.fields+","+source.timestamp+" AS occurred_at FROM "+source.from+
			" WHERE "+source.workspace+" AND "+source.timestamp+">=? AND "+source.timestamp+"<=?")
		args = append(args, wsID, since, cursor.AsOf)
	}
	query := "SELECT id,kind,task_id,session_id,title,occurred_at FROM (" + strings.Join(parts, " UNION ALL ") + ") AS events"
	if cursor.ID != "" {
		query += " WHERE occurred_at<? OR (occurred_at=? AND id>?)"
		args = append(args, cursor.At, cursor.At, cursor.ID)
	}
	query += " ORDER BY occurred_at DESC,id ASC LIMIT ?"
	args = append(args, recentActivityPageSize+1)
	out := &WorkspaceActivityPage{Events: []WorkspaceActivityEvent{}}
	if err := r.ro.SelectContext(ctx, &out.Events, r.ro.Rebind(query), args...); err != nil {
		return nil, err
	}
	if len(out.Events) > recentActivityPageSize {
		out.Events = out.Events[:recentActivityPageSize]
		last := out.Events[len(out.Events)-1]
		out.NextCursor = &WorkspaceActivityCursor{AsOf: cursor.AsOf, At: last.OccurredAt, ID: last.ID}
	}
	return out, nil
}
