package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/office/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

var ErrInvalidChatProject = errors.New("project is unavailable in this workspace")

var ErrChatMessageConflict = errors.New("message submission already used with different content")

// AgentChatPage is ordered oldest first. Before is the exclusive cursor for the previous page.
type AgentChatPage struct {
	Messages []models.TaskComment `json:"messages"`
	Before   string               `json:"before,omitempty"`
}

func (r *Repository) AgentChatHistory(ctx context.Context, workspaceID, agentID, before string) (AgentChatPage, error) {
	const pageSize = 50
	page := AgentChatPage{Messages: []models.TaskComment{}}
	query := `SELECT c.* FROM task_comments c JOIN office_agent_chats a ON a.task_id=c.task_id
 WHERE a.workspace_id=? AND a.agent_profile_id=?`
	args := []any{workspaceID, agentID}
	if before != "" {
		query += ` AND (c.created_at,c.id) < (SELECT p.created_at,p.id FROM task_comments p WHERE p.id=? AND p.task_id=a.task_id)`
		args = append(args, before)
	}
	query += ` ORDER BY c.created_at DESC,c.id DESC LIMIT ?`
	if err := r.ro.SelectContext(ctx, &page.Messages, r.ro.Rebind(query), append(args, pageSize+1)...); err != nil {
		return page, err
	}
	if len(page.Messages) > pageSize {
		page.Messages = page.Messages[:pageSize]
		page.Before = page.Messages[pageSize-1].ID
	}
	slices.Reverse(page.Messages)
	return page, nil
}

// SaveAgentChatMessage creates the backing task on the first send. The unique conversation
// key and message identity arbitrate concurrent first sends and network retries in the database.
func (r *Repository) SaveAgentChatMessage(ctx context.Context, workspaceID, agentID, actor, key, body, projectID string) (*models.TaskComment, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	taskID, err := ensureAgentChat(ctx, tx, workspaceID, agentID)
	if err != nil {
		return nil, err
	}
	ns, err := uuid.Parse(taskID)
	if err != nil {
		return nil, err
	}
	id := uuid.NewSHA1(ns, []byte(actor+"\x00"+key)).String()
	result, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO task_comments
 (id,task_id,author_type,author_id,source,body,created_at) VALUES (?,?,'user',?,'office_agent_chat',?,?)
 ON CONFLICT(id) DO NOTHING`), id, taskID, actor, body, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	created, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if created == 1 && projectID != "" {
		var project string
		if err := tx.GetContext(ctx, &project, tx.Rebind("SELECT id FROM office_projects WHERE id=? AND workspace_id=? AND status!='archived'"), projectID, workspaceID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrInvalidChatProject
			}
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, tx.Rebind("INSERT INTO office_agent_chat_message_projects (comment_id,project_id) VALUES (?,?)"), id, projectID); err != nil {
			return nil, err
		}
	} else if created == 0 {
		var original string
		if err := tx.GetContext(ctx, &original, tx.Rebind("SELECT COALESCE((SELECT project_id FROM office_agent_chat_message_projects WHERE comment_id=?),'')"), id); err != nil {
			return nil, err
		}
		if original != projectID {
			return nil, ErrChatMessageConflict
		}
	}
	var msg models.TaskComment
	err = tx.GetContext(ctx, &msg, tx.Rebind("SELECT * FROM task_comments WHERE task_id=? AND id=?"), taskID, id)
	if err != nil {
		return nil, err
	}
	if msg.AuthorID != actor || msg.Body != body || msg.AuthorType != "user" {
		return nil, ErrChatMessageConflict
	}
	return &msg, tx.Commit()
}

func ensureAgentChat(ctx context.Context, tx *sqlx.Tx, workspaceID, agentID string) (string, error) {
	candidate := uuid.NewString()
	res, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO office_agent_chats
 (workspace_id,agent_profile_id,task_id) VALUES (?,?,?) ON CONFLICT(workspace_id,agent_profile_id) DO NOTHING`), workspaceID, agentID, candidate)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n == 0 {
		var id string
		err = tx.GetContext(ctx, &id, tx.Rebind("SELECT task_id FROM office_agent_chats WHERE workspace_id=? AND agent_profile_id=?"), workspaceID, agentID)
		return id, err
	}
	now := time.Now().UTC()
	res, err = tx.ExecContext(ctx, tx.Rebind(`INSERT INTO tasks
 (id,workspace_id,workflow_id,title,state,origin,created_at,updated_at)
 SELECT ?,id,office_workflow_id,'Agent chat','IN_PROGRESS',?,?,? FROM workspaces
 WHERE id=? AND COALESCE(office_workflow_id,'')!=''`), candidate, taskmodels.TaskOriginOfficeAgentChat, now, now, workspaceID)
	if err != nil {
		return "", err
	}
	n, err = res.RowsAffected()
	if err == nil && n != 1 {
		return "", sql.ErrNoRows
	}
	return candidate, err
}

func (r *Repository) SaveAgentChatReply(ctx context.Context, taskID, agentID, turnID, body string) (bool, error) {
	ns, err := uuid.Parse(taskID)
	if err != nil {
		return false, err
	}
	id := uuid.NewSHA1(ns, []byte("turn:"+turnID)).String()
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`INSERT INTO task_comments
 (id,task_id,author_type,author_id,source,body,created_at)
 SELECT ?,task_id,'agent',agent_profile_id,'session',?,? FROM office_agent_chats
 WHERE task_id=? AND agent_profile_id=? ON CONFLICT(id) DO NOTHING`), id, body, time.Now().UTC(), taskID, agentID)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows == 1, err
}

func (r *Repository) AgentChatRecipient(ctx context.Context, taskID string) (string, error) {
	var agentID string
	err := r.ro.GetContext(ctx, &agentID, r.ro.Rebind("SELECT agent_profile_id FROM office_agent_chats WHERE task_id=?"), taskID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return agentID, err
}

// AgentChatWorkspace returns an empty result for ordinary runs and tasks.
func (r *Repository) AgentChatWorkspace(ctx context.Context, id string, run bool) (string, error) {
	query := "SELECT workspace_id FROM office_agent_chats WHERE task_id=?"
	if run {
		query = "SELECT a.workspace_id FROM runs r JOIN office_agent_chats a ON a.task_id=" + dialect.JSONExtract(r.ro.DriverName(), "r.payload", "task_id") + " WHERE r.id=?"
	}
	var ws string
	err := r.ro.GetContext(ctx, &ws, r.ro.Rebind(query), id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return ws, err
}

func (r *Repository) RecordChatDelivery(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind("INSERT INTO office_agent_chat_deliveries (comment_id) VALUES (?) ON CONFLICT(comment_id) DO NOTHING"), id)
	return err
}

type ChatActivity struct {
	Kind string    `db:"type" json:"kind"`
	At   time.Time `db:"created_at" json:"at"`
}

type ChatDelivery struct {
	CommentRunStatus
	Activity *ChatActivity
}

// A receipt survives run-log retention. Once Office accepted a send, a client replay cannot wake it again.
func (r *Repository) AgentChatDelivery(ctx context.Context, ids []string) (map[string]ChatDelivery, error) {
	runStates, err := r.GetRunsByCommentIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	states := make(map[string]ChatDelivery, len(runStates))
	for id, run := range runStates {
		states[id] = ChatDelivery{CommentRunStatus: run}
	}
	if len(ids) == 0 {
		return states, nil
	}
	if err := r.projectChatActivity(ctx, states); err != nil {
		return nil, err
	}
	query, args, err := sqlx.In("SELECT comment_id FROM office_agent_chat_deliveries WHERE comment_id IN (?)", ids)
	if err != nil {
		return nil, err
	}
	var delivered []string
	if err = r.ro.SelectContext(ctx, &delivered, r.ro.Rebind(query), args...); err != nil {
		return nil, err
	}
	for _, id := range delivered {
		if _, ok := states[id]; !ok {
			states[id] = ChatDelivery{CommentRunStatus: CommentRunStatus{Status: "received"}}
		}
	}
	return states, nil
}

// A scheduler claim can outlive a turn or cover session startup. Report working
// only after the agent produces output on the current chat turn.
func (r *Repository) projectChatActivity(ctx context.Context, states map[string]ChatDelivery) error {
	comments := make(map[string]string)
	var runs []string
	for id, state := range states {
		if state.Status == "claimed" || state.Status == "running" {
			comments[state.RunID] = id
			runs = append(runs, state.RunID)
			state.Status = "claimed"
			states[id] = state
		}
	}
	if len(runs) == 0 {
		return nil
	}
	query, args, err := sqlx.In(`SELECT r.id, latest.type, latest.created_at FROM runs r
 JOIN task_sessions s ON s.id=r.session_id AND s.agent_profile_id=r.agent_profile_id
 JOIN office_agent_chats a ON a.task_id=s.task_id AND a.agent_profile_id=r.agent_profile_id
 JOIN task_session_messages latest ON latest.id=(
  SELECT m.id FROM task_session_turns t JOIN task_session_messages m ON m.turn_id=t.id
  WHERE t.task_session_id=s.id AND t.started_at>=r.claimed_at AND t.completed_at IS NULL
  AND m.author_type='agent' AND m.type IN ('thinking','message','tool_call','tool_execute')
  ORDER BY m.created_at DESC,m.id DESC LIMIT 1)
 WHERE r.id IN (?) AND s.state='RUNNING' AND s.task_id=`+dialect.JSONExtract(r.ro.DriverName(), "r.payload", "task_id"), runs)
	if err != nil {
		return err
	}
	var active []struct {
		ID string `db:"id"`
		ChatActivity
	}
	if err := r.ro.SelectContext(ctx, &active, r.ro.Rebind(query), args...); err != nil {
		return err
	}
	for _, run := range active {
		id := comments[run.ID]
		state := states[id]
		state.Status = "running"
		state.Activity = &run.ChatActivity
		states[id] = state
	}
	return nil
}

func (r *Repository) ChatMessageForRetry(ctx context.Context, workspaceID, agentID, actor, id string) (*models.TaskComment, error) {
	var m models.TaskComment
	err := r.ro.GetContext(ctx, &m, r.ro.Rebind(`SELECT c.* FROM task_comments c JOIN office_agent_chats a ON a.task_id=c.task_id
 WHERE a.workspace_id=? AND a.agent_profile_id=? AND c.id=? AND c.author_id=? AND c.author_type='user' AND c.source='office_agent_chat'`), workspaceID, agentID, id, actor)
	return &m, err
}
