package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

// Commit the return address with the outbound message, before its creation event can wake the worker.
func (r *Repository) createChatHandoff(ctx context.Context, comment *models.TaskComment) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = r.insertTaskComment(ctx, tx, comment); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO office_agent_chat_handoffs(comment_id,source_run_id,chat_id,project_id,worker_id)
 SELECT ?,r.id,ch.task_id,t.project_id,`+RunnerProjection("t")+`
 FROM runs r JOIN task_sessions s ON s.id=r.session_id AND s.agent_profile_id=r.agent_profile_id
 JOIN office_agent_chats ch ON ch.task_id=s.task_id AND ch.agent_profile_id=r.agent_profile_id AND ch.workspace_id=r.workspace_id
 JOIN tasks t ON t.id=? AND t.workspace_id=ch.workspace_id
 JOIN office_agent_chat_project_access g ON g.project_id=t.project_id AND g.agent_profile_id=ch.agent_profile_id
 WHERE r.id=? AND r.status='claimed' AND r.reason IN ('task_comment','handoff_completed') AND r.agent_profile_id=?
 AND t.state NOT IN ('COMPLETED','FAILED','CANCELLED') AND t.archived_at IS NULL AND t.is_ephemeral=0
 AND COALESCE(t.origin,'')!='coordinator'`+andNotAutomationOriginT+`
 AND t.project_id=`+dialect.JSONExtract(r.db.DriverName(), "r.capabilities", "chat_project_id")+`
 AND COALESCE(`+RunnerProjection("t")+`,'') NOT IN ('',r.agent_profile_id)`), comment.ID, comment.TaskID, comment.ChatSourceRunID, comment.AuthorID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrChatProjectDenied
	}
	return tx.Commit()
}

type ChatHandoffResult struct {
	CommentID   string `db:"comment_id"`
	ReturnKey   string `db:"return_key"`
	AgentID     string `db:"agent_id"`
	ChatID      string `db:"chat_id"`
	TaskID      string `db:"task_id"`
	WorkerRunID string `db:"worker_run_id"`
	Outcome     string `db:"outcome"`
	Summary     string `db:"summary"`
}

const chatHandoffKeySQL = "('chat_handoff:' || h.comment_id)"
const chatHandoffRetryPrefixSQL = "(" + chatHandoffKeySQL + " || ':retry:')"

func chatHandoffKeyMatches(column string) string {
	return "(" + column + "=" + chatHandoffKeySQL + " OR substr(" + column + ",1,length(" +
		chatHandoffRetryPrefixSQL + "))=" + chatHandoffRetryPrefixSQL + ")"
}

const chatHandoffScope = ` FROM office_agent_chat_handoffs h
 JOIN office_agent_chats ch ON ch.task_id=h.chat_id
 JOIN task_comments m ON m.id=h.comment_id AND m.author_id=ch.agent_profile_id AND m.author_type='agent'
 JOIN tasks t ON t.id=m.task_id AND t.project_id=h.project_id AND t.workspace_id=ch.workspace_id AND t.archived_at IS NULL
 JOIN office_projects p ON p.id=h.project_id AND p.workspace_id=ch.workspace_id AND p.status!='archived'
 JOIN office_agent_chat_project_access g ON g.project_id=h.project_id AND g.agent_profile_id=ch.agent_profile_id `

func (r *Repository) ReadyChatHandoffs(ctx context.Context) ([]ChatHandoffResult, error) {
	var results []ChatHandoffResult
	driver := r.ro.DriverName()
	// Each pause-blocked attempt gets one successor key. The absence of that
	// successor leaves the result recoverable across restarts.
	err := r.ro.SelectContext(ctx, &results, `SELECT h.comment_id,ch.agent_profile_id AS agent_id,h.chat_id,t.id AS task_id,
 w.id AS worker_run_id, COALESCE(NULLIF(w.outcome,''),w.status) AS outcome, COALESCE(w.output_summary,'') AS summary,
 COALESCE(`+chatHandoffRetryPrefixSQL+` || paused.id,`+chatHandoffKeySQL+`) AS return_key`+chatHandoffScope+`
 JOIN runs src ON src.id=h.source_run_id AND src.status IN ('finished','failed','cancelled')
 JOIN runs w ON w.agent_profile_id=h.worker_id AND w.workspace_id=ch.workspace_id AND w.reason='task_comment'
 AND (w.idempotency_key=('task_comment:' || m.id) OR substr(w.idempotency_key,1,length('task_comment:' || m.id || ':'))=('task_comment:' || m.id || ':'))
 AND w.actor_kind='agent' AND w.actor_id=ch.agent_profile_id AND `+dialect.JSONExtract(driver, "w.payload", "comment_id")+`=m.id
 AND `+dialect.JSONExtract(driver, "w.payload", "task_id")+`=t.id
 LEFT JOIN runs paused ON paused.agent_profile_id=ch.agent_profile_id AND paused.workspace_id=ch.workspace_id
 AND paused.reason='handoff_completed' AND paused.actor_kind='system' AND `+chatHandoffKeyMatches("paused.idempotency_key")+`
 AND COALESCE(paused.session_id,'')=''
 AND ((paused.status='finished' AND paused.outcome='workspace_paused') OR
      (paused.status='cancelled' AND paused.cancel_reason='workspace_paused' AND paused.claimed_at IS NULL))
 WHERE (h.queued=FALSE OR paused.id IS NOT NULL) AND w.status IN ('finished','failed','cancelled')
 AND NOT EXISTS (SELECT 1 FROM runs successor WHERE successor.idempotency_key=`+chatHandoffRetryPrefixSQL+` || paused.id)
 AND NOT EXISTS (SELECT 1 FROM office_workspace_pauses pause WHERE pause.workspace_id=ch.workspace_id AND pause.released_at IS NULL)
 ORDER BY w.finished_at,h.comment_id`)
	return results, err
}

func (r *Repository) MarkChatHandoffQueued(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind("UPDATE office_agent_chat_handoffs SET queued=TRUE WHERE comment_id=?"), id)
	return err
}

// Resolve a result wake from the scheduler's private idempotency key and the still-authorized target.
func (r *Repository) chatHandoffRunProject(ctx context.Context, runID, agentID, workspaceID, chatID string) (string, error) {
	var project string
	err := r.ro.GetContext(ctx, &project, r.ro.Rebind(`SELECT COALESCE((SELECT h.project_id`+chatHandoffScope+`
 WHERE `+chatHandoffKeyMatches("wake.idempotency_key")+` AND ch.agent_profile_id=wake.agent_profile_id
 AND ch.workspace_id=wake.workspace_id AND ch.task_id=?),'') FROM runs wake
 WHERE wake.id=? AND wake.agent_profile_id=? AND wake.workspace_id=? AND wake.reason='handoff_completed'
 AND wake.actor_kind='system' AND wake.status='claimed' AND substr(wake.idempotency_key,1,13)='chat_handoff:'`), chatID, runID, agentID, workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err == nil && project == "" {
		return "", ErrChatProjectDenied
	}
	return project, err
}
