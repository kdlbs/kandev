package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func (r *Repository) AgentChatProjectAccess(ctx context.Context, workspaceID, agentID string) ([]string, error) {
	ids := []string{}
	err := r.ro.SelectContext(ctx, &ids, r.ro.Rebind(`
        SELECT g.project_id FROM office_agent_chat_project_access g
        JOIN office_projects p ON p.id=g.project_id
        WHERE g.agent_profile_id=? AND p.workspace_id=? AND p.status!='archived'
        ORDER BY g.project_id
    `), agentID, workspaceID)
	return ids, err
}

func (r *Repository) SetAgentChatProjectAccess(ctx context.Context, workspaceID, agentID, projectID string, enabled bool) error {
	if !enabled {
		_, err := r.db.ExecContext(ctx, r.db.Rebind(`
            DELETE FROM office_agent_chat_project_access WHERE project_id=? AND agent_profile_id=?
            AND EXISTS (SELECT 1 FROM office_projects WHERE id=? AND workspace_id=?)
        `), projectID, agentID, projectID, workspaceID)
		return err
	}
	res, err := r.db.ExecContext(ctx, r.db.Rebind(`
        INSERT INTO office_agent_chat_project_access (project_id,agent_profile_id)
        SELECT p.id,a.id FROM office_projects p
        JOIN agent_profiles a ON a.workspace_id=p.workspace_id
        WHERE p.id=? AND p.workspace_id=? AND p.status!='archived' AND a.id=? AND a.deleted_at IS NULL
        ON CONFLICT(project_id,agent_profile_id) DO UPDATE SET agent_profile_id=excluded.agent_profile_id
    `), projectID, workspaceID, agentID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrInvalidChatProject
	}
	return err
}

type agentChatTarget struct {
	Runner  string `db:"runner"`
	State   string `db:"state"`
	Granted bool   `db:"granted"`
}

func (r *Repository) chatTarget(ctx context.Context, workspaceID, projectID, agentID, targetID string) (*agentChatTarget, error) {
	var target agentChatTarget
	err := r.ro.GetContext(ctx, &target, r.ro.Rebind(`SELECT `+RunnerProjection("t")+` AS runner, t.state,
        EXISTS(SELECT 1 FROM office_agent_chat_project_access g WHERE g.project_id=t.project_id AND g.agent_profile_id=?) AS granted
        FROM tasks t JOIN office_projects p ON p.id=t.project_id AND p.workspace_id=t.workspace_id
        JOIN agent_profiles a ON a.id=? AND a.workspace_id=t.workspace_id AND a.deleted_at IS NULL
        WHERE t.id=? AND t.workspace_id=? AND t.project_id=? AND p.status!='archived'
        AND t.archived_at IS NULL AND t.is_ephemeral=0 AND COALESCE(t.origin,'')!=?`+andNotAutomationOriginT),
		agentID, agentID, targetID, workspaceID, projectID, taskmodels.TaskOriginCoordinator)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &target, err
}

// Resolve the persisted, active chat binding again on every call. A permission
// or project move made while a turn is running takes effect on its next call.
func (r *Repository) AgentChatReadProject(ctx context.Context, runID, agentID, workspaceID, chatID, targetID string) (string, error) {
	project, err := r.AgentChatRunProject(ctx, runID, agentID, workspaceID, chatID)
	if errors.Is(err, ErrChatProjectDenied) || (err == nil && project == "") {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	target, err := r.chatTarget(ctx, workspaceID, project, agentID, targetID)
	if err != nil || target == nil || (!target.Granted && target.Runner != agentID) {
		return "", err
	}
	return project, nil
}

func (r *Repository) AgentChatReadProjectForSession(ctx context.Context, workspaceID, chatID, sessionID, targetID string) (string, error) {
	var active struct {
		RunID   string `db:"id"`
		AgentID string `db:"agent_profile_id"`
	}
	err := r.ro.GetContext(ctx, &active, r.ro.Rebind(`
        SELECT r.id,r.agent_profile_id FROM runs r
        JOIN task_sessions s ON s.id=r.session_id AND s.agent_profile_id=r.agent_profile_id
        JOIN office_agent_chats a ON a.task_id=s.task_id AND a.agent_profile_id=r.agent_profile_id AND a.workspace_id=r.workspace_id
        WHERE r.status='claimed' AND r.workspace_id=? AND a.task_id=? AND s.id=?
        ORDER BY r.claimed_at DESC LIMIT 1
    `), workspaceID, chatID, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return r.AgentChatReadProject(ctx, active.RunID, active.AgentID, workspaceID, chatID, targetID)
}

// Coordinator chat can route work to the existing runner. The recipient's
// Office run still uses its own role, task scope, and scheduler admission.
func (r *Repository) AgentChatCanDelegateTask(ctx context.Context, runID, agentID, workspaceID, chatID, targetID, recipientID string) (bool, error) {
	project, err := r.AgentChatRunProject(ctx, runID, agentID, workspaceID, chatID)
	if errors.Is(err, ErrChatProjectDenied) || (err == nil && project == "") {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	target, err := r.chatTarget(ctx, workspaceID, project, agentID, targetID)
	if err != nil || target == nil || !target.Granted || target.Runner == "" ||
		(recipientID != "" && target.Runner != recipientID) {
		return false, err
	}
	switch target.State {
	case "COMPLETED", "FAILED", "CANCELLED":
		return false, nil
	}
	agent, err := r.GetAgentInstance(ctx, agentID)
	if err != nil {
		return false, err
	}
	perms := shared.ResolvePermissions(shared.AgentRole(agent.Role), agent.Permissions)
	return shared.HasPermission(perms, shared.PermCanAssignTasks), nil
}
