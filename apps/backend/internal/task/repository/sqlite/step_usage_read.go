package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/common/usagecorrection"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/stepusage"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// StepUsageCorrection is one active correction entry with its saved
// destination step stamp.
type StepUsageCorrection struct {
	Entry usagecorrection.Entry
	Stamp stepusage.Stamp
}

// ReadTaskStepUsage reads one task's evidence in a single read snapshot. A
// non-empty workspaceID must own the task in that snapshot.
func (r *Repository) ReadTaskStepUsage(
	ctx context.Context, taskID, workspaceID string, now time.Time,
) (*stepusage.Evidence, error) {
	tx, err := r.ro.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin step usage snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := requireTaskWorkspaceTx(ctx, tx, taskID, workspaceID); err != nil {
		return nil, err
	}
	read, err := OpenStepUsageSnapshot(ctx, tx, workspaceID, now)
	if err != nil {
		return nil, err
	}
	found, err := read(ctx, []string{taskID})
	if err != nil {
		return nil, err
	}
	evidence := found[taskID]
	if evidence == nil {
		return nil, fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	return evidence, nil
}

func requireTaskWorkspaceTx(ctx context.Context, tx *sqlx.Tx, taskID, workspaceID string) error {
	if workspaceID == "" {
		return nil
	}
	var current sql.NullString
	err := tx.QueryRowxContext(ctx, tx.Rebind(`SELECT workspace_id FROM tasks WHERE id = ?`), taskID).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("read task workspace: %w", err)
	}
	if current.String != workspaceID {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, taskID)
	}
	return nil
}

// ReadStepUsageCorrections loads active correction entries in applied order.
func ReadStepUsageCorrections(ctx context.Context, tx *sqlx.Tx) ([]StepUsageCorrection, error) {
	rows, err := tx.QueryxContext(ctx, `
		SELECT payload, step_stamps FROM task_usage_corrections
		WHERE undone_at IS NULL ORDER BY applied_at ASC, correction_id ASC`)
	if err != nil {
		return nil, fmt.Errorf("read usage corrections: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []StepUsageCorrection
	for rows.Next() {
		var payload string
		var stamps sql.NullString
		if err := rows.Scan(&payload, &stamps); err != nil {
			return nil, fmt.Errorf("scan usage correction: %w", err)
		}
		var entries []usagecorrection.Entry
		if err := json.Unmarshal([]byte(payload), &entries); err != nil {
			continue
		}
		var saved []*struct {
			StepID       string `json:"step_id"`
			TransitionID int64  `json:"transition_id"`
		}
		if stamps.String != "" {
			// A malformed stamp list falls back to the destination turn.
			_ = json.Unmarshal([]byte(stamps.String), &saved)
		}
		for i, entry := range entries {
			item := StepUsageCorrection{Entry: entry}
			if i < len(saved) && saved[i] != nil {
				item.Stamp = stepusage.Stamp{StepID: saved[i].StepID, TransitionID: saved[i].TransitionID}
			}
			out = append(out, item)
		}
	}
	return out, rows.Err()
}

// StepUsageBatch reads the evidence of several tasks. Missing tasks are absent
// from the result.
type StepUsageBatch = func(ctx context.Context, taskIDs []string) (map[string]*stepusage.Evidence, error)

// OpenStepUsageSnapshot returns a reader bound to the caller's snapshot, so the
// task breakdown and workspace statistics read the same evidence. An empty
// workspaceID uses each task's current workspace.
func OpenStepUsageSnapshot(ctx context.Context, tx *sqlx.Tx, workspaceID string, now time.Time) (StepUsageBatch, error) {
	corrections, err := ReadStepUsageCorrections(ctx, tx)
	if err != nil {
		return nil, err
	}
	byTask := map[string][]StepUsageCorrection{}
	for _, correction := range corrections {
		entry := correction.Entry
		byTask[entry.TaskID] = append(byTask[entry.TaskID], correction)
		if entry.Kind == correctionKindMove && entry.SourceTaskID != "" && entry.SourceTaskID != entry.TaskID {
			byTask[entry.SourceTaskID] = append(byTask[entry.SourceTaskID], correction)
		}
	}
	return func(ctx context.Context, taskIDs []string) (map[string]*stepusage.Evidence, error) {
		if len(taskIDs) == 0 {
			return map[string]*stepusage.Evidence{}, nil
		}
		reader := &stepUsageReader{
			ctx: ctx, tx: tx, ids: taskIDs, now: now, workspaceID: workspaceID,
			tasks: map[string]*stepUsageTask{},
			steps: map[string]stepusage.LiveStep{}, workflows: map[string]stepusage.LiveWorkflow{},
		}
		return reader.read(byTask)
	}, nil
}

type stepUsageTask struct {
	evidence *stepusage.Evidence
	// hidden are existing turns excluded from turn history.
	hidden map[string]stepusage.Stamp
}

type stepUsageReader struct {
	ctx         context.Context
	tx          *sqlx.Tx
	ids         []string
	now         time.Time
	workspaceID string
	tasks       map[string]*stepUsageTask
	// steps and workflows are shared by the batch; they are only looked up.
	steps     map[string]stepusage.LiveStep
	workflows map[string]stepusage.LiveWorkflow
}

func (s *stepUsageReader) read(
	corrections map[string][]StepUsageCorrection,
) (map[string]*stepusage.Evidence, error) {
	var events map[string]*stepUsageEvents
	for _, read := range []func() error{
		s.loadTasks, s.transitions, s.closures, s.turns, s.turnCounts, s.retained,
		s.children, s.pauses, s.waits,
		func() (err error) { events, err = s.events(); return err },
		s.ledger,
	} {
		if err := read(); err != nil {
			return nil, err
		}
	}
	out := make(map[string]*stepusage.Evidence, len(s.tasks))
	for id, task := range s.tasks {
		task.applyUsage(id, events[id], corrections[id])
		out[id] = task.evidence
	}
	// Names come last: corrections can add step stamps.
	if err := s.names(); err != nil {
		return nil, err
	}
	return out, nil
}

// query runs a statement whose every "IN (?)" binds the batch's task IDs.
func (s *stepUsageReader) query(query string, scan func(*sqlx.Rows) error) error {
	args := make([]any, strings.Count(query, "IN (?)"))
	for i := range args {
		args[i] = s.ids
	}
	return s.queryArgs(query, args, scan)
}

func (s *stepUsageReader) queryArgs(query string, args []any, scan func(*sqlx.Rows) error) error {
	query, args, err := sqlx.In(query, args...)
	if err != nil {
		return err
	}
	rows, err := s.tx.QueryxContext(s.ctx, s.tx.Rebind(query), args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *stepUsageReader) loadTasks() error {
	return s.query(`SELECT id, state, archived_at, workflow_id, workspace_id FROM tasks WHERE id IN (?)`,
		func(rows *sqlx.Rows) error {
			var id string
			var state, workflowID, workspaceID sql.NullString
			var archivedAt sql.NullTime
			if err := rows.Scan(&id, &state, &archivedAt, &workflowID, &workspaceID); err != nil {
				return fmt.Errorf("scan step usage task: %w", err)
			}
			in := stepusage.Input{
				Now: s.now, WorkspaceID: s.workspaceID, CurrentWorkflowID: workflowID.String,
				Steps: s.steps, Workflows: s.workflows,
			}
			if in.WorkspaceID == "" {
				in.WorkspaceID = workspaceID.String
			}
			finished := v1.TaskState(state.String) == v1.TaskStateCompleted ||
				v1.TaskState(state.String) == v1.TaskStateCancelled
			in.Status = stepusage.TaskStatus{
				Closed: finished || archivedAt.Valid, ArchivedOnly: !finished && archivedAt.Valid,
			}
			if archivedAt.Valid {
				in.Status.ArchivedAt = &archivedAt.Time
			}
			s.tasks[id] = &stepUsageTask{
				evidence: &stepusage.Evidence{Input: in}, hidden: map[string]stepusage.Stamp{},
			}
			return nil
		})
}

func (s *stepUsageReader) transitions() error {
	return s.query(`
		SELECT task_id, id, to_workflow_id, to_workflow_step_id, to_workspace_id, to_workflow_name,
			to_workflow_step_name, occurred_at
		FROM task_step_transitions WHERE task_id IN (?) ORDER BY id ASC`, func(rows *sqlx.Rows) error {
		var taskID string
		var t stepusage.Transition
		var workflowID, stepID, workspaceID, workflowName, stepName sql.NullString
		if err := rows.Scan(&taskID, &t.ID, &workflowID, &stepID, &workspaceID, &workflowName, &stepName,
			&t.OccurredAt); err != nil {
			return fmt.Errorf("scan step usage transition: %w", err)
		}
		t.WorkflowID, t.StepID, t.WorkspaceID = workflowID.String, stepID.String, workspaceID.String
		t.WorkflowName, t.StepName = workflowName.String, stepName.String
		if task := s.tasks[taskID]; task != nil {
			task.evidence.Input.Transitions = append(task.evidence.Input.Transitions, t)
		}
		return nil
	})
}

func (s *stepUsageReader) closures() error {
	return s.query(`SELECT task_id, kind, occurred_at FROM task_closure_events WHERE task_id IN (?) ORDER BY id ASC`,
		func(rows *sqlx.Rows) error {
			var taskID string
			var c stepusage.Closure
			if err := rows.Scan(&taskID, &c.Kind, &c.At); err != nil {
				return fmt.Errorf("scan task closure: %w", err)
			}
			if task := s.tasks[taskID]; task != nil {
				task.evidence.Input.Closures = append(task.evidence.Input.Closures, c)
			}
			return nil
		})
}

func liveSessionState(state string) bool {
	switch models.TaskSessionState(state) {
	case models.TaskSessionStateCreated, models.TaskSessionStateStarting,
		models.TaskSessionStateRunning, models.TaskSessionStateWaitingForInput:
		return true
	default:
		return false
	}
}

func countedTurnPredicate(driver string) string {
	return fmt.Sprintf("(%s) AND NOT (%s)",
		turnHistoryPredicate(driver, "turn_row"), turnLifecycleOnlyPredicate(driver, "turn_row"))
}

func (s *stepUsageReader) turns() error {
	return s.query(fmt.Sprintf(`
		SELECT turn_row.task_id, turn_row.id, turn_row.task_session_id, turn_row.execution_profile_id,
			turn_row.started_at, turn_row.completed_at, turn_row.metadata,
			COALESCE(session.agent_profile_id, ''), COALESCE(session.state, ''),
			CASE WHEN %s THEN 1 ELSE 0 END
		FROM task_session_turns turn_row
		LEFT JOIN task_sessions session ON session.id = turn_row.task_session_id
		WHERE turn_row.task_id IN (?)
		ORDER BY turn_row.started_at ASC, turn_row.id ASC`, countedTurnPredicate(s.tx.DriverName())),
		func(rows *sqlx.Rows) error {
			var taskID string
			var turn stepusage.Turn
			var profile, sessionProfile, state string
			var metadata sql.NullString
			var startedAt, endedAt sql.NullTime
			var isCounted int
			if err := rows.Scan(&taskID, &turn.ID, &turn.SessionID, &profile, &startedAt, &endedAt, &metadata,
				&sessionProfile, &state, &isCounted); err != nil {
				return fmt.Errorf("scan step usage turn: %w", err)
			}
			task := s.tasks[taskID]
			if task == nil {
				return nil
			}
			stamp := decodeTurnStepStamp(metadata.String)
			turn.Stamp = stepusage.Stamp{StepID: stamp.stepID.String, TransitionID: stamp.transitionID.Int64}
			if isCounted == 0 {
				task.hidden[turn.ID] = turn.Stamp
				return nil
			}
			turn.ProfileID = profile
			if turn.ProfileID == "" {
				turn.ProfileID = sessionProfile
			}
			turn.StartedAt, turn.Live = startedAt.Time, liveSessionState(state)
			if endedAt.Valid {
				turn.EndedAt = &endedAt.Time
			}
			turn.EndUnknown = turnEndUnknown(stamp.endUnknown, startedAt, endedAt)
			task.evidence.Input.Turns = append(task.evidence.Input.Turns, turn)
			return nil
		})
}

// turnCounts is the reconciliation count, read apart from the turns.
func (s *stepUsageReader) turnCounts() error {
	return s.query(fmt.Sprintf(`
		SELECT task_id, COUNT(*) FROM (
			SELECT turn_row.task_id, turn_row.id FROM task_session_turns turn_row
			WHERE turn_row.task_id IN (?) AND %s
			UNION
			SELECT task_id, turn_id FROM task_deleted_session_intervals
			WHERE task_id IN (?) AND kind = 'turn'
		) counted GROUP BY task_id`, countedTurnPredicate(s.tx.DriverName())), func(rows *sqlx.Rows) error {
		var taskID string
		var count int
		if err := rows.Scan(&taskID, &count); err != nil {
			return fmt.Errorf("scan turn count: %w", err)
		}
		if task := s.tasks[taskID]; task != nil {
			task.evidence.Ledger.Turns = count
		}
		return nil
	})
}

// retained adds the intervals copied from deleted sessions.
func (s *stepUsageReader) retained() error {
	return s.query(`
		SELECT task_id, session_id, turn_id, kind, agent_profile_id, workflow_step_id, workflow_transition_id,
			started_at, ended_at, end_unknown
		FROM task_deleted_session_intervals WHERE task_id IN (?) ORDER BY started_at ASC, source_id ASC`,
		func(rows *sqlx.Rows) error {
			var taskID, sessionID, turnID, kind, profile string
			var stepID sql.NullString
			var transitionID sql.NullInt64
			var startedAt, endedAt sql.NullTime
			var endUnknown int
			if err := rows.Scan(&taskID, &sessionID, &turnID, &kind, &profile, &stepID, &transitionID,
				&startedAt, &endedAt, &endUnknown); err != nil {
				return fmt.Errorf("scan retained interval: %w", err)
			}
			task := s.tasks[taskID]
			if task == nil {
				return nil
			}
			var end *time.Time
			if endedAt.Valid {
				end = &endedAt.Time
			}
			in := &task.evidence.Input
			if kind == IntervalKindChild {
				in.Children = append(in.Children, stepusage.Child{
					TurnID: turnID, SessionID: sessionID, ProfileID: profile, StartedAt: startedAt.Time, EndedAt: end,
				})
				return nil
			}
			in.Turns = append(in.Turns, stepusage.Turn{
				ID: turnID, SessionID: sessionID, ProfileID: profile,
				Stamp:     stepusage.Stamp{StepID: stepID.String, TransitionID: transitionID.Int64},
				StartedAt: startedAt.Time, EndedAt: end, EndUnknown: endUnknown == 1,
			})
			return nil
		})
}

func (s *stepUsageReader) children() error {
	return s.query(`
		SELECT c.task_id, c.turn_id, c.task_session_id, c.observed_at, c.settled_at,
			COALESCE(session.agent_profile_id, '')
		FROM task_session_subagents c
		LEFT JOIN task_sessions session ON session.id = c.task_session_id
		WHERE c.task_id IN (?)`, func(rows *sqlx.Rows) error {
		var taskID string
		var child stepusage.Child
		var turnID sql.NullString
		var startedAt, endedAt sql.NullTime
		if err := rows.Scan(&taskID, &turnID, &child.SessionID, &startedAt, &endedAt, &child.ProfileID); err != nil {
			return fmt.Errorf("scan child interval: %w", err)
		}
		child.TurnID, child.StartedAt = turnID.String, startedAt.Time
		if endedAt.Valid {
			child.EndedAt = &endedAt.Time
		}
		if task := s.tasks[taskID]; task != nil {
			task.evidence.Input.Children = append(task.evidence.Input.Children, child)
		}
		return nil
	})
}

func (s *stepUsageReader) pauses() error {
	return s.query(`SELECT task_id, turn_id, kind, started_at, ended_at FROM task_turn_pauses WHERE task_id IN (?)`,
		func(rows *sqlx.Rows) error {
			var taskID string
			var pause stepusage.Pause
			var endedAt sql.NullTime
			if err := rows.Scan(&taskID, &pause.TurnID, &pause.Kind, &pause.StartedAt, &endedAt); err != nil {
				return fmt.Errorf("scan turn pause: %w", err)
			}
			if endedAt.Valid {
				pause.EndedAt = &endedAt.Time
			}
			if task := s.tasks[taskID]; task != nil {
				task.evidence.Input.Pauses = append(task.evidence.Input.Pauses, pause)
			}
			return nil
		})
}

func (s *stepUsageReader) waits() error {
	return s.query(`SELECT task_id, state, created_at, ended_at, updated_at FROM workflow_waits WHERE task_id IN (?)`,
		func(rows *sqlx.Rows) error {
			var taskID, state string
			var wait stepusage.Wait
			var endedAt sql.NullTime
			var updatedAt time.Time
			if err := rows.Scan(&taskID, &state, &wait.StartedAt, &endedAt, &updatedAt); err != nil {
				return fmt.Errorf("scan workflow wait: %w", err)
			}
			if state != models.WorkflowWaitStateRegistered && state != models.WorkflowWaitStateWaiting {
				end := updatedAt
				if endedAt.Valid {
					end = endedAt.Time
				}
				wait.EndedAt = &end
			}
			if task := s.tasks[taskID]; task != nil {
				task.evidence.Input.Waits = append(task.evidence.Input.Waits, wait)
			}
			return nil
		})
}

// referencedSteps lists every step the batch's evidence names, from the ledger
// or from a turn, usage, retained or correction stamp.
func (s *stepUsageReader) referencedSteps() []string {
	seen := map[string]bool{}
	for _, task := range s.tasks {
		in := task.evidence.Input
		for _, t := range in.Transitions {
			seen[t.StepID] = true
		}
		for _, turn := range in.Turns {
			seen[turn.Stamp.StepID] = true
		}
		for _, event := range in.Events {
			seen[event.Stamp.StepID] = true
		}
	}
	delete(seen, "")
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// liveSteps loads the referenced steps that still exist, with their workflows.
func (s *stepUsageReader) liveSteps() error {
	ids := s.referencedSteps()
	if len(ids) == 0 {
		return nil
	}
	return s.queryArgs(`
		SELECT step.id, step.name, step.workflow_id, workflow.workspace_id, step.position, workflow.name
		FROM workflow_steps step JOIN workflows workflow ON workflow.id = step.workflow_id
		WHERE step.id IN (?)`, []any{ids}, func(rows *sqlx.Rows) error {
		var id string
		var step stepusage.LiveStep
		var workflow stepusage.LiveWorkflow
		if err := rows.Scan(&id, &step.Name, &step.WorkflowID, &step.WorkspaceID, &step.Position,
			&workflow.Name); err != nil {
			return fmt.Errorf("scan live step: %w", err)
		}
		workflow.WorkspaceID = step.WorkspaceID
		s.steps[id] = step
		s.workflows[step.WorkflowID] = workflow
		return nil
	})
}

// names loads the live steps and workflows referenced by the evidence.
func (s *stepUsageReader) names() error {
	if err := s.liveSteps(); err != nil {
		return err
	}
	return s.query(`
		SELECT id, name, workspace_id FROM workflows
		WHERE id IN (SELECT workflow_id FROM tasks WHERE id IN (?))
		   OR id IN (SELECT to_workflow_id FROM task_step_transitions WHERE task_id IN (?))`,
		func(rows *sqlx.Rows) error {
			var id string
			var workflow stepusage.LiveWorkflow
			if err := rows.Scan(&id, &workflow.Name, &workflow.WorkspaceID); err != nil {
				return fmt.Errorf("scan live workflow: %w", err)
			}
			s.workflows[id] = workflow
			return nil
		})
}

type stepUsageEvents struct {
	rows   []*models.TaskUsageEvent
	stamps map[string]stepusage.Stamp
}

// events reads only the columns the calculator and the correction overlay use.
func (s *stepUsageReader) events() (map[string]*stepUsageEvents, error) {
	out := map[string]*stepUsageEvents{}
	err := s.query(`
		SELECT task_id, id, usage_event_id, session_id, turn_id, agent_profile_id, model, native_scope,
			tokens_in, tokens_cached_read, tokens_cached_write, tokens_out, tokens_thought,
			reasoning_output_tokens, tokens_total, cost_subcents, cost_source, estimated, occurred_at,
			workflow_step_id, workflow_transition_id
		FROM task_usage_events WHERE task_id IN (?)
		ORDER BY task_id, occurred_at ASC, id ASC`, func(rows *sqlx.Rows) error {
		event := &models.TaskUsageEvent{}
		var sessionID, turnID, stepID sql.NullString
		var cachedRead, cachedWrite, tokensOut, thought, reasoning, transitionID sql.NullInt64
		if err := rows.Scan(&event.TaskID, &event.ID, &event.UsageEventID, &sessionID, &turnID,
			&event.AgentProfileID, &event.Model, &event.NativeScope,
			&event.TokensIn, &cachedRead, &cachedWrite, &tokensOut, &thought,
			&reasoning, &event.TokensTotal, &event.CostSubcents, &event.CostSource, &event.Estimated,
			&event.OccurredAt, &stepID, &transitionID); err != nil {
			return fmt.Errorf("scan step usage event: %w", err)
		}
		event.SessionID, event.TurnID = sessionID.String, turnID.String
		event.TokensCachedRead, event.TokensCachedWrite = nullInt64ToPtr(cachedRead), nullInt64ToPtr(cachedWrite)
		event.TokensOut, event.TokensThought = nullInt64ToPtr(tokensOut), nullInt64ToPtr(thought)
		event.ReasoningOutputTokens = nullInt64ToPtr(reasoning)
		task := out[event.TaskID]
		if task == nil {
			task = &stepUsageEvents{stamps: map[string]stepusage.Stamp{}}
			out[event.TaskID] = task
		}
		task.rows = append(task.rows, event)
		task.stamps[event.UsageEventID] = stepusage.Stamp{StepID: stepID.String, TransitionID: transitionID.Int64}
		return nil
	})
	return out, err
}

// ledger reads the raw amounts GetTaskUsageTotals reports, in the same snapshot
// as the evidence. applyUsage overlays the corrections.
func (s *stepUsageReader) ledger() error {
	return s.query(`
		SELECT task_id, COUNT(*), COALESCE(SUM(tokens_total), 0), COALESCE(SUM(cost_subcents), 0)
		FROM task_usage_events WHERE task_id IN (?) GROUP BY task_id`, func(rows *sqlx.Rows) error {
		var taskID string
		var events, tokens, cost int64
		if err := rows.Scan(&taskID, &events, &tokens, &cost); err != nil {
			return fmt.Errorf("read step usage totals: %w", err)
		}
		if task := s.tasks[taskID]; task != nil {
			ledger := &task.evidence.Ledger
			ledger.Events, ledger.Tokens, ledger.CostSubcents = events, tokens, cost
		}
		return nil
	})
}

// applyUsage adds effective contributions. A moved or added contribution takes
// its destination's saved stamp, never the source event's.
func (t *stepUsageTask) applyUsage(taskID string, events *stepUsageEvents, corrections []StepUsageCorrection) {
	if events == nil {
		events = &stepUsageEvents{stamps: map[string]stepusage.Stamp{}}
	}
	var entries []usagecorrection.Entry
	for _, correction := range corrections {
		entry := correction.Entry
		entries = append(entries, entry)
		if entry.TaskID == taskID && (entry.Kind == correctionKindMove || entry.Kind == correctionKindAdd) {
			events.stamps[entry.TargetEventID] = correction.Stamp
		}
	}
	ledger := &t.evidence.Ledger
	totals := models.TaskUsageTotals{
		EventCount: ledger.Events, TokensTotal: ledger.Tokens, CostSubcents: ledger.CostSubcents,
	}
	overlayUsageTotals(&totals, entries, "", taskID)
	ledger.Events, ledger.Tokens, ledger.CostSubcents = totals.EventCount, totals.TokensTotal, totals.CostSubcents
	for _, event := range applyUsageCorrectionOverlay(events.rows, entries, taskID, "") {
		t.evidence.Input.Events = append(t.evidence.Input.Events, t.stepEvent(event, events.stamps[event.UsageEventID]))
	}
}

func (t *stepUsageTask) stepEvent(event *models.TaskUsageEvent, stamp stepusage.Stamp) stepusage.Event {
	out := stepusage.Event{
		TurnID: event.TurnID, SessionID: event.SessionID, ProfileID: event.AgentProfileID,
		Model: event.Model, NativeScope: event.NativeScope, Stamp: stamp,
		Tokens: stepusage.Tokens{
			In: event.TokensIn, CachedRead: coalesceInt64(event.TokensCachedRead),
			CachedWrite: coalesceInt64(event.TokensCachedWrite), Out: coalesceInt64(event.TokensOut),
			Thought: coalesceInt64(event.TokensThought), Total: event.TokensTotal,
			Reasoning: coalesceInt64(event.ReasoningOutputTokens),
		},
		Cost: event.CostSubcents, CostSource: event.CostSource, Estimated: event.Estimated,
		OccurredAt: event.OccurredAt,
	}
	// A turn hidden from history still has timing evidence; it is not lost.
	if turnStamp, hidden := t.hidden[event.TurnID]; hidden {
		if out.Stamp == (stepusage.Stamp{}) {
			out.Stamp = turnStamp
		}
		out.TurnID = ""
	}
	return out
}
