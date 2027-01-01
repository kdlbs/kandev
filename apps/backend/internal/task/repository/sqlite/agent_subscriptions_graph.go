package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"

	"github.com/kandev/kandev/internal/db/dialect"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

func rejectAgentSubscriptionCycle(ctx context.Context, tx *sqlx.Tx, candidate, existing *models.AgentSubscription) error {
	if candidate.Mode != models.AgentSubscriptionModeWait {
		return nil
	}
	if candidate.TargetKind != models.AgentSubscriptionTargetTask && candidate.TargetKind != models.AgentSubscriptionTargetSession {
		return nil
	}
	var rows []struct {
		ID         string `db:"id"`
		Subscriber string `db:"subscriber_session_id"`
		Kind       string `db:"target_kind"`
		Task       string `db:"target_task_id"`
		Session    string `db:"target_session_id"`
	}
	if err := tx.SelectContext(ctx, &rows, tx.Rebind(`SELECT id, subscriber_session_id, target_kind, target_task_id, target_session_id FROM agent_subscriptions WHERE workspace_id = ? AND status = 'active' AND mode = 'wait'`), candidate.WorkspaceID); err != nil {
		return fmt.Errorf("load subscription graph: %w", err)
	}
	edges := make(map[string][]string)
	for _, row := range rows {
		if existing != nil && row.ID == existing.ID {
			continue
		}
		target := ""
		switch models.AgentSubscriptionTargetKind(row.Kind) {
		case models.AgentSubscriptionTargetTask:
			target = "task:" + row.Task
		case models.AgentSubscriptionTargetSession:
			target = "session:" + row.Session
		}
		if target != "" {
			edges["session:"+row.Subscriber] = append(edges["session:"+row.Subscriber], target)
		}
	}
	var members []struct {
		Task    string `db:"task_id"`
		Session string `db:"id"`
	}
	if err := tx.SelectContext(ctx, &members, tx.Rebind(`SELECT s.task_id, s.id FROM task_sessions s JOIN tasks t ON t.id = s.task_id WHERE t.workspace_id = ?`), candidate.WorkspaceID); err != nil {
		return fmt.Errorf("load subscription graph membership: %w", err)
	}
	for _, member := range members {
		edges["task:"+member.Task] = append(edges["task:"+member.Task], "session:"+member.Session)
	}
	target := "task:" + candidate.TargetTaskID
	if candidate.TargetKind == models.AgentSubscriptionTargetSession {
		target = "session:" + candidate.TargetSessionID
	}

	if agentSubscriptionGraphReaches(edges, target, "session:"+candidate.SubscriberSessionID) {
		return repoerrors.ErrAgentSubscriptionWouldNeverSettle
	}
	return nil
}

func agentSubscriptionGraphReaches(edges map[string][]string, target, subscriber string) bool {
	stack := []string{target}
	seen := map[string]bool{}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if node == subscriber {
			return true
		}
		if seen[node] {
			continue
		}
		seen[node] = true
		stack = append(stack, edges[node]...)
	}
	return false
}

// validateAgentSubscriptionMembership locks the authoritative membership rows
// after the workspace admission lock, in stable order.
func validateAgentSubscriptionMembership(ctx context.Context, tx *sqlx.Tx, candidate *models.AgentSubscription) error {
	if candidate.TargetKind == models.AgentSubscriptionTargetSession && candidate.TargetSessionID == candidate.SubscriberSessionID {
		return repoerrors.ErrAgentSubscriptionTargetUnavailable
	}
	tasks := []string{candidate.SubscriberTaskID}
	if candidate.TargetKind == models.AgentSubscriptionTargetTask || candidate.TargetKind == models.AgentSubscriptionTargetSession {
		tasks = append(tasks, candidate.TargetTaskID)
	}
	sort.Strings(tasks)
	suffix := ""
	if dialect.IsPostgres(tx.DriverName()) {
		suffix = forUpdateClause
	}
	for i, id := range tasks {
		if i > 0 && id == tasks[i-1] {
			continue
		}
		var row struct {
			Workspace string       `db:"workspace_id"`
			Archived  sql.NullTime `db:"archived_at"`
		}
		err := tx.GetContext(ctx, &row, tx.Rebind(`SELECT workspace_id, archived_at FROM tasks WHERE id = ?`+suffix), id)
		if err == sql.ErrNoRows {
			return repoerrors.ErrAgentSubscriptionTargetUnavailable
		}
		if err != nil {
			return err
		}
		if row.Workspace != candidate.WorkspaceID || row.Archived.Valid {
			return repoerrors.ErrAgentSubscriptionTargetUnavailable
		}
	}
	return validateAgentSubscriptionSessions(ctx, tx, candidate, suffix)
}

func validateAgentSubscriptionSessions(ctx context.Context, tx *sqlx.Tx, candidate *models.AgentSubscription, suffix string) error {
	sessions := []string{candidate.SubscriberSessionID}
	if candidate.TargetKind == models.AgentSubscriptionTargetSession {
		sessions = append(sessions, candidate.TargetSessionID)
	}
	sort.Strings(sessions)
	for i, id := range sessions {
		if i > 0 && id == sessions[i-1] {
			continue
		}
		var row struct {
			Task  string                  `db:"task_id"`
			State models.TaskSessionState `db:"state"`
		}
		err := tx.GetContext(ctx, &row, tx.Rebind(`SELECT task_id, state FROM task_sessions WHERE id = ?`+suffix), id)
		if err == sql.ErrNoRows {
			return repoerrors.ErrAgentSubscriptionTargetUnavailable
		}
		if err != nil {
			return err
		}
		if id == candidate.SubscriberSessionID && row.Task != candidate.SubscriberTaskID {
			return repoerrors.ErrAgentSubscriptionTargetUnavailable
		}
		if id == candidate.TargetSessionID && candidate.TargetKind == models.AgentSubscriptionTargetSession {
			if row.Task != candidate.TargetTaskID {
				return repoerrors.ErrAgentSubscriptionTargetUnavailable
			}
			if row.State == models.TaskSessionStateCompleted || row.State == models.TaskSessionStateCancelled {
				return repoerrors.ErrAgentSubscriptionTargetUnavailable
			}
		}
	}
	return nil
}
