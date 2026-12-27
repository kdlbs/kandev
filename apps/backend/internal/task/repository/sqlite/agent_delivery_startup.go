package sqlite

import (
	"context"
	"database/sql"

	"github.com/kandev/kandev/internal/task/models"
)

// Startup hints only decide which effects to retry. The settlement transaction
// still checks projection, ownership, supersession and the exact workflow receipt.
const startupSettlementQuery = `
		SELECT e.effect_key, e.stream_id, e.sequence, e.effect_type, e.state, e.created_at,
		       e.session_id, e.incarnation_id, e.harness_generation, e.submission_id, e.turn_id, e.outcome,
		       COALESCE(s.dispatch_attempt_id, ''),
		       (e.state <> ? OR s.id IS NULL OR s.state <> e.outcome OR s.outcome <> e.outcome
		        OR w.effect_key IS NOT NULL
		        OR EXISTS (SELECT 1 FROM agent_delivery_effects newer
		                   WHERE newer.effect_type = e.effect_type AND newer.submission_id = e.submission_id
		                     AND newer.stream_id = e.stream_id AND newer.sequence > e.sequence)
		        OR e.submission_id IN (
		            SELECT delivery_submission_id FROM session_recovery_blocks
		            WHERE consumer_reference = 'agent_delivery'
		              AND (state = ? OR (state = ? AND authorized_action = ?))))
		FROM agent_delivery_effects e
		LEFT JOIN agent_delivery_submissions s ON s.id = e.submission_id AND s.session_id = e.session_id
		     AND s.incarnation_id = e.incarnation_id AND s.harness_generation = e.harness_generation
		LEFT JOIN agent_delivery_effects w ON w.effect_key = 'workflow.on_turn_complete:' || e.turn_id
		     AND w.effect_type = 'workflow.on_turn_complete' AND w.state = ? AND w.completed_at IS NOT NULL
		     AND w.outcome IN (?, ?, ?, ?)
		     AND w.session_id = e.session_id AND w.incarnation_id = e.incarnation_id
		     AND w.harness_generation = e.harness_generation AND w.submission_id = e.submission_id
		     AND w.stream_id = e.stream_id AND w.sequence = e.sequence AND w.turn_id = e.turn_id
		WHERE e.effect_type = ? AND e.state <> ?
		ORDER BY e.created_at, e.stream_id, e.sequence`

func (r *Repository) ListStartupAgentDeliverySettlements(
	ctx context.Context, claims map[models.DeliveryDispatch]struct{},
) ([]*models.AgentDeliveryEffect, error) {
	sessions, err := r.startupDeliverySessions(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(startupSettlementQuery),
		models.DeliveryEffectBlockResolved, models.RecoveryBlockOpen, models.RecoveryBlockResolved,
		models.RecoveryBlockActionTaskArchived, models.DeliveryEffectCompleted,
		models.DeliveryWorkflowOutcomeApplied, models.DeliveryWorkflowOutcomeNoAutomaticTransition,
		models.DeliveryWorkflowOutcomeNotRequired, models.DeliveryWorkflowOutcomeStoppedRecovery,
		models.DeliveryTerminalEffectType, models.DeliveryEffectCompleted)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var effects []*models.AgentDeliveryEffect
	var e models.AgentDeliveryEffect
	var attempt string
	var retry bool
	for rows.Next() {
		if err := rows.Scan(&e.EffectKey, &e.StreamID, &e.Sequence, &e.EffectType, &e.State, &e.CreatedAt,
			&e.SessionID, &e.IncarnationID, &e.HarnessGeneration, &e.SubmissionID, &e.TurnID, &e.Outcome,
			&attempt, &retry); err != nil {
			return nil, err
		}
		_, claimed := claims[models.DeliveryDispatch{SessionID: e.SessionID, AttemptID: attempt}]
		if retry || claimed || sessions[e.SessionID].needsRepair(&e) {
			candidate := e
			effects = append(effects, &candidate)
		}
	}
	return effects, rows.Err()
}

type startupDeliverySession struct {
	incarnation string
	turn        string
	generation  int64
	recovery    models.AgentDeliveryRecovery
}

func (s *startupDeliverySession) needsRepair(e *models.AgentDeliveryEffect) bool {
	// Missing or unreadable hints defer to the guarded settlement path.
	if s == nil {
		return true
	}
	if s.incarnation != e.IncarnationID {
		return false
	}
	// An idle runtime can still need its active session state repaired.
	if s.turn != "" && s.turn == e.TurnID && s.generation == e.HarnessGeneration {
		return true
	}
	return agentDeliveryRecoveryMatchesClearIdentity(s.recovery, e.SessionID, e.IncarnationID, e.SubmissionID, e.HarnessGeneration) &&
		(s.recovery.Phase != models.AgentDeliveryRecoverySettled || s.recovery.StreamID != e.StreamID)
}

// Decode notices once per session. Only a current turn with a live executor
// can repair the active session state without a workflow receipt.
func (r *Repository) startupDeliverySessions(ctx context.Context) (map[string]*startupDeliverySession, error) {
	rows, err := r.ro.QueryxContext(ctx, r.ro.Rebind(`
		SELECT ts.id, COALESCE(ts.queue_incarnation_id, ''), ts.metadata,
		       CASE WHEN ts.state IN (?, ?) AND EXISTS (
		          SELECT 1 FROM executors_running er WHERE er.session_id = ts.id AND er.agent_execution_id <> '')
		       THEN (SELECT CASE WHEN tr.completed_at IS NOT NULL THEN tr.id END
		             FROM task_session_turns tr WHERE tr.task_session_id = ts.id
		             ORDER BY tr.started_at DESC, tr.created_at DESC, tr.id DESC LIMIT 1) END,
		       (SELECT COALESCE(MAX(generation), 0) FROM harness_session_generations
		        WHERE session_id = ts.id AND incarnation_id = ts.queue_incarnation_id)
		FROM task_sessions ts WHERE ts.id IN (
		    SELECT session_id FROM agent_delivery_effects WHERE effect_type = ? AND state = ?)`),
		models.TaskSessionStateStarting, models.TaskSessionStateRunning, models.DeliveryTerminalEffectType, models.DeliveryEffectBlockResolved)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	sessions := make(map[string]*startupDeliverySession)
	for rows.Next() {
		var id string
		var metadata, turn sql.NullString
		var session startupDeliverySession
		if err := rows.Scan(&id, &session.incarnation, &metadata, &turn, &session.generation); err != nil {
			return nil, err
		}
		session.turn = turn.String
		// A superseded terminal can retire without ever reading the notice.
		// Leave malformed hints out so the writer decides if it needs the notice.
		decoded, err := decodeAgentDeliveryMetadata(metadata)
		if err != nil {
			continue
		}
		session.recovery, _, err = agentDeliveryRecoveryFromMetadata(decoded)
		if err != nil {
			continue
		}
		sessions[id] = &session
	}
	return sessions, rows.Err()
}
