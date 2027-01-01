package sqlite

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestRenderPendingInteractionQueryReplacesNamedParts(t *testing.T) {
	query := renderPendingInteractionQuery(pendingInteractionQueryParts{
		scopedSessions:              "scoped-sessions",
		currentTurnOrder:            "current-turn-order",
		currentTurnPredicate:        "current-turn-predicate",
		nonTerminalSessionPredicate: "non-terminal-session-predicate",
		pendingIDExpr:               "pending-id-expr",
		clarificationMessageType:    "clarification-message-type",
		statusExpr:                  "status-expr",
		presentationExpr:            "presentation-expr",
		pendingStatus:               "pending-status",
		pendingInteractionColumns:   "pending-interaction-columns",
		permissionOrder:             "permission-order",
		permissionMessageType:       "permission-message-type",
	})
	if strings.Contains(query, "{{") {
		t.Fatalf("rendered query contains an unresolved named placeholder: %s", query)
	}
	for _, want := range []string{
		"scoped-sessions",
		"current-turn-order",
		"current-turn-predicate",
		"non-terminal-session-predicate",
		"pending-id-expr",
		"clarification-message-type",
		"status-expr",
		"presentation-expr",
		"pending-status",
		"pending-interaction-columns",
		"permission-order",
		"permission-message-type",
	} {
		if !strings.Contains(query, want) {
			t.Errorf("rendered query does not contain replacement %q", want)
		}
	}
}

func createInteractionMessage(
	t *testing.T,
	repo *Repository,
	id, taskID, sessionID, turnID string,
	msgType models.MessageType,
	metadata map[string]interface{},
	createdAt time.Time,
) {
	t.Helper()
	if err := repo.CreateMessage(context.Background(), &models.Message{
		ID:            id,
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		AuthorType:    models.MessageAuthorAgent,
		Content:       id,
		Type:          msgType,
		Metadata:      metadata,
		CreatedAt:     createdAt,
	}); err != nil {
		t.Fatalf("CreateMessage(%s): %v", id, err)
	}
}

func interactionMessageIDs(messages []*models.Message) []string {
	out := make([]string, 0, len(messages))
	for _, message := range messages {
		out = append(out, message.ID)
	}
	return out
}

func TestListPendingInteractionsReturnsBothKinds(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.August, 20, 9, 0, 0, 0, time.UTC)

	seedPendingActionSession(t, repo, "task-perm", "session-perm")
	createPendingActionTurn(t, repo, "task-perm", "session-perm", "turn-perm", base, base)
	createInteractionMessage(t, repo, "perm-1", "task-perm", "session-perm", "turn-perm",
		models.MessageTypePermissionRequest, map[string]interface{}{
			"pending_id":   "pending-perm",
			"tool_call_id": "call-1",
			"options": []interface{}{
				map[string]interface{}{"option_id": "allow", "name": "Allow", "kind": "allow_once"},
			},
		}, base)

	seedPendingActionSession(t, repo, "task-clar", "session-clar")
	createPendingActionTurn(t, repo, "task-clar", "session-clar", "turn-clar", base, base)
	createClarificationBundleMessage(t, repo, "clar-1", "task-clar", "session-clar", "turn-clar", "pending-clar", "q1", base)
	createClarificationBundleMessage(t, repo, "clar-2", "task-clar", "session-clar", "turn-clar", "pending-clar", "q2", base.Add(time.Second))

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	want := map[string]bool{"perm-1": true, "clar-1": true, "clar-2": true}
	if len(got) != len(want) {
		t.Fatalf("pending interactions = %v, want %v", interactionMessageIDs(got), want)
	}
	for _, message := range got {
		if !want[message.ID] {
			t.Fatalf("unexpected pending interaction %q in %v", message.ID, interactionMessageIDs(got))
		}
	}
}

func TestListPendingInteractionsItemKeysOnlyNarrowPermissionRequests(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.August, 20, 9, 0, 0, 0, time.UTC)

	seedPendingActionSession(t, repo, "task-perm-a", "session-perm-a")
	createPendingActionTurn(t, repo, "task-perm-a", "session-perm-a", "turn-perm-a", base, base)
	createInteractionMessage(t, repo, "perm-a", "task-perm-a", "session-perm-a", "turn-perm-a",
		models.MessageTypePermissionRequest, map[string]interface{}{"request_id": "request-a"}, base)
	seedPendingActionSession(t, repo, "task-perm-b", "session-perm-b")
	createPendingActionTurn(t, repo, "task-perm-b", "session-perm-b", "turn-perm-b", base, base)
	createInteractionMessage(t, repo, "perm-b", "task-perm-b", "session-perm-b", "turn-perm-b",
		models.MessageTypePermissionRequest, map[string]interface{}{"request_id": "request-b"}, base.Add(time.Second))
	seedPendingActionSession(t, repo, "task-clar", "session-clar")
	createPendingActionTurn(t, repo, "task-clar", "session-clar", "turn-clar", base, base)
	createClarificationBundleMessage(t, repo, "clar-a", "task-clar", "session-clar", "turn-clar", "pending-clar", "q1", base.Add(2*time.Second))

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{
		ItemKeys: []string{"session-perm-a:request-a"},
	})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	if ids := interactionMessageIDs(got); len(ids) != 2 || ids[0] != "perm-a" || ids[1] != "clar-a" {
		t.Fatalf("interactions with a permission item key = %v, want permission-a and clarification", ids)
	}
	mixedKinds, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{
		Kinds:    []string{string(models.InteractionKindPermission), string(models.InteractionKindClarification)},
		ItemKeys: []string{"session-perm-a:request-a"},
	})
	if err != nil {
		t.Fatalf("ListPendingInteractions with mixed kinds and permission item key: %v", err)
	}
	if ids := interactionMessageIDs(mixedKinds); len(ids) != 2 || ids[0] != "perm-a" || ids[1] != "clar-a" {
		t.Fatalf("mixed-kind interaction filter = %v, want permission-a and clarification", ids)
	}
	largeKeys := []string{"session-perm-a:request-a"}
	for i := 0; i < inboxFilterChunkSize+1; i++ {
		largeKeys = append(largeKeys, fmt.Sprintf("missing-session-%03d:request", i))
	}
	got, err = repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{ItemKeys: largeKeys})
	if err != nil {
		t.Fatalf("ListPendingInteractions with a large ItemKeys filter: %v", err)
	}
	if ids := interactionMessageIDs(got); len(ids) != 2 || ids[0] != "perm-a" || ids[1] != "clar-a" {
		t.Fatalf("large ItemKeys interaction filter = %v, want permission-a and clarification", ids)
	}
}

func TestListPendingInteractionsFiltersWorkspaceBeforeCurrentTurnResolution(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	now := time.Date(2026, time.August, 20, 9, 0, 0, 0, time.UTC)
	for _, item := range []struct {
		taskID, sessionID, workspaceID string
		archived                       bool
	}{
		{"task-a", "session-a", "workspace-a", false}, {"task-b", "session-b", "workspace-b", false}, {"task-c", "session-c", "workspace-a", true},
	} {
		if err := repo.CreateTask(ctx, &models.Task{ID: item.taskID, Title: item.taskID, WorkspaceID: item.workspaceID}); err != nil {
			t.Fatalf("CreateTask(%s): %v", item.taskID, err)
		}
		if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: item.sessionID, TaskID: item.taskID, State: models.TaskSessionStateWaitingForInput}); err != nil {
			t.Fatalf("CreateTaskSession(%s): %v", item.sessionID, err)
		}
		turnID := "turn-" + item.sessionID
		createPendingActionTurn(t, repo, item.taskID, item.sessionID, turnID, now, now)
		createInteractionMessage(t, repo, "message-"+item.sessionID, item.taskID, item.sessionID, turnID,
			models.MessageTypePermissionRequest, map[string]interface{}{"pending_id": "pending-" + item.sessionID}, now)
		if item.archived {
			if err := repo.ArchiveTask(ctx, item.taskID); err != nil {
				t.Fatalf("ArchiveTask(%s): %v", item.taskID, err)
			}
		}
	}

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{WorkspaceID: "workspace-a", ExcludeArchivedTasks: true})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	if len(got) != 1 || got[0].TaskID != "task-a" {
		t.Fatalf("workspace interactions = %+v, want only task-a", got)
	}
}

func seedWorkspaceScopePopulation(t *testing.T, repo *Repository, total int) {
	t.Helper()
	ctx := context.Background()
	tx, err := repo.db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatalf("BeginTxx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for i := 0; i < total; i++ {
		taskID := fmt.Sprintf("scope-task-%05d", i)
		sessionID := fmt.Sprintf("scope-session-%05d", i)
		workspaceID := "workspace-a"
		if i%2 == 1 {
			workspaceID = "workspace-b"
		}
		if _, err := tx.ExecContext(ctx, repo.db.Rebind(`INSERT INTO tasks (id, workspace_id, title, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`), taskID, workspaceID, taskID, now, now); err != nil {
			t.Fatalf("insert scoped task %d: %v", i, err)
		}
		if _, err := tx.ExecContext(ctx, repo.db.Rebind(`INSERT INTO task_sessions (id, task_id, state, started_at, updated_at) VALUES (?, ?, ?, ?, ?)`), sessionID, taskID, models.TaskSessionStateRunning, now, now); err != nil {
			t.Fatalf("insert scoped session %d: %v", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	for i, workspaceID := range []string{"workspace-a", "workspace-b"} {
		taskID := fmt.Sprintf("scope-task-%05d", i)
		sessionID := fmt.Sprintf("scope-session-%05d", i)
		turnID := "scope-turn-" + workspaceID
		createPendingActionTurn(t, repo, taskID, sessionID, turnID, now, now)
		createInteractionMessage(t, repo, "scope-message-"+workspaceID, taskID, sessionID, turnID,
			models.MessageTypePermissionRequest, map[string]interface{}{"pending_id": "scope-pending-" + workspaceID}, now)
	}
}

func TestListPendingInteractionsWorkspaceScopeWithTenThousandSessions(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedWorkspaceScopePopulation(t, repo, 10_000)
	filter := models.PendingInteractionFilter{WorkspaceID: "workspace-a", Kinds: []string{string(models.InteractionKindPermission)}}
	got, err := repo.ListPendingInteractions(context.Background(), filter)
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	if len(got) != 1 || got[0].TaskID != "scope-task-00000" {
		t.Fatalf("workspace-scoped interactions = %+v, want only scope-task-00000", got)
	}
	query, args := buildPendingInteractionQuery(repo.ro.DriverName(), filter)
	rows, err := repo.ro.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+repo.ro.Rebind(query), args...)
	if err != nil {
		t.Fatalf("explain workspace-scoped query: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var details []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatalf("scan query plan: %v", err)
		}
		details = append(details, detail)
	}
	plan := strings.Join(details, "\n")
	if !strings.Contains(plan, "idx_tasks_workspace_archived") {
		t.Fatalf("query plan does not show the indexed workspace scope: %s", plan)
	}
	workspaceScope := strings.Index(query, "t.workspace_id = ?")
	currentTurn := strings.Index(query, "current_turn AS")
	if workspaceScope < 0 || currentTurn < 0 || workspaceScope > currentTurn {
		t.Fatalf("workspace filter is not inside the scope before current-turn resolution: %s", query)
	}
}

// TestListPendingInteractionsAgreesWithPendingActionProjection pins the whole
// point of the durable read: it must reach exactly the same verdict as the
// compact pending-action projection the native list surfaces render. The
// approved-permission case is the concrete false positive reported against
// Kandev 0.90.0 — the turn completed, the only permission row is durably
// approved, and the session snapshot still reads WAITING_FOR_INPUT. A
// state-only consumer claims attention is owed; both projections must not.
func TestListPendingInteractionsAgreesWithPendingActionProjection(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.August, 20, 10, 0, 0, 0, time.UTC)

	// Resolved: approved permission on a session still reading WAITING_FOR_INPUT.
	seedPendingActionSession(t, repo, "task-approved", "session-approved")
	createPendingActionTurn(t, repo, "task-approved", "session-approved", "turn-approved", base, base)
	createInteractionMessage(t, repo, "perm-approved", "task-approved", "session-approved", "turn-approved",
		models.MessageTypePermissionRequest, map[string]interface{}{
			"pending_id": "pending-approved",
			"status":     string(models.InteractionStatusApproved),
		}, base)

	// Genuinely pending: an unanswered permission on the current turn.
	seedPendingActionSession(t, repo, "task-owed", "session-owed")
	createPendingActionTurn(t, repo, "task-owed", "session-owed", "turn-owed", base, base)
	createInteractionMessage(t, repo, "perm-owed", "task-owed", "session-owed", "turn-owed",
		models.MessageTypePermissionRequest, map[string]interface{}{"pending_id": "pending-owed"}, base)

	sessionIDs := []string{"session-approved", "session-owed"}
	actions, err := repo.GetPendingActionsBySessionIDs(ctx, sessionIDs)
	if err != nil {
		t.Fatalf("GetPendingActionsBySessionIDs: %v", err)
	}
	interactions, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{SessionIDs: sessionIDs})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}

	bySession := map[string]bool{}
	for _, message := range interactions {
		bySession[message.TaskSessionID] = true
	}
	for _, sessionID := range sessionIDs {
		_, projectionSaysPending := actions[sessionID]
		if projectionSaysPending != bySession[sessionID] {
			t.Fatalf("session %s: pending-action projection=%v, interaction list=%v (must agree)",
				sessionID, projectionSaysPending, bySession[sessionID])
		}
	}
	if bySession["session-approved"] {
		t.Fatal("approved permission reported as an owed interaction")
	}
	if !bySession["session-owed"] {
		t.Fatal("unanswered permission not reported as an owed interaction")
	}
}

func TestListPendingInteractionsExcludesSupersededTurnAndTerminalSession(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.August, 20, 11, 0, 0, 0, time.UTC)

	// A clarification stranded on a superseded turn.
	seedPendingActionSession(t, repo, "task-old", "session-old")
	createPendingActionTurn(t, repo, "task-old", "session-old", "turn-old", base, base)
	createClarificationBundleMessage(t, repo, "clar-old", "task-old", "session-old", "turn-old", "pending-old", "q1", base)
	createPendingActionTurn(t, repo, "task-old", "session-old", "turn-new", base.Add(time.Minute), base.Add(time.Minute))
	createPendingActionMessage(t, repo, "ordinary-new", "task-old", "session-old", "turn-new",
		models.MessageTypeMessage, "<missing>", base.Add(time.Minute))

	// A pending clarification on a session that has since gone terminal.
	seedPendingActionSession(t, repo, "task-done", "session-done")
	createPendingActionTurn(t, repo, "task-done", "session-done", "turn-done", base, base)
	createClarificationBundleMessage(t, repo, "clar-done", "task-done", "session-done", "turn-done", "pending-done", "q1", base)
	session, err := repo.GetTaskSession(ctx, "session-done")
	if err != nil {
		t.Fatalf("GetTaskSession: %v", err)
	}
	session.State = models.TaskSessionStateCompleted
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("UpdateTaskSession: %v", err)
	}

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("pending interactions = %v, want none", interactionMessageIDs(got))
	}
}

// TestListPendingInteractionsReportsOnlyNewestPermissionOfTurn mirrors the
// pending-action projection's latest-permission rule: an older permission row
// in the same turn is not independently answerable, so surfacing it would
// hand a plugin an id whose response the agent has already moved past.
func TestListPendingInteractionsReportsOnlyNewestPermissionOfTurn(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.August, 20, 12, 0, 0, 0, time.UTC)

	seedPendingActionSession(t, repo, "task-multi", "session-multi")
	createPendingActionTurn(t, repo, "task-multi", "session-multi", "turn-multi", base, base)
	createInteractionMessage(t, repo, "perm-older", "task-multi", "session-multi", "turn-multi",
		models.MessageTypePermissionRequest, map[string]interface{}{"pending_id": "pending-older"}, base)
	createInteractionMessage(t, repo, "perm-newer", "task-multi", "session-multi", "turn-multi",
		models.MessageTypePermissionRequest, map[string]interface{}{"pending_id": "pending-newer"}, base.Add(time.Second))

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	if len(got) != 1 || got[0].ID != "perm-newer" {
		t.Fatalf("pending interactions = %v, want [perm-newer]", interactionMessageIDs(got))
	}
}

func TestListPendingInteractionsFilters(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.August, 20, 13, 0, 0, 0, time.UTC)

	seedPendingActionSession(t, repo, "task-a", "session-a")
	createPendingActionTurn(t, repo, "task-a", "session-a", "turn-a", base, base)
	createInteractionMessage(t, repo, "perm-a", "task-a", "session-a", "turn-a",
		models.MessageTypePermissionRequest, map[string]interface{}{"pending_id": "pending-a"}, base)

	seedPendingActionSession(t, repo, "task-b", "session-b")
	createPendingActionTurn(t, repo, "task-b", "session-b", "turn-b", base, base)
	createClarificationBundleMessage(t, repo, "clar-b", "task-b", "session-b", "turn-b", "pending-b", "q1", base)

	cases := []struct {
		name   string
		filter models.PendingInteractionFilter
		want   []string
	}{
		{"by session", models.PendingInteractionFilter{SessionIDs: []string{"session-a"}}, []string{"perm-a"}},
		{"by task", models.PendingInteractionFilter{TaskIDs: []string{"task-b"}}, []string{"clar-b"}},
		{"by kind", models.PendingInteractionFilter{
			Kinds: []string{string(models.InteractionKindClarification)},
		}, []string{"clar-b"}},
		{"session and task must both match", models.PendingInteractionFilter{
			SessionIDs: []string{"session-a"}, TaskIDs: []string{"task-b"},
		}, nil},
		{"unknown kind matches nothing", models.PendingInteractionFilter{Kinds: []string{"nope"}}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ListPendingInteractions(ctx, tc.filter)
			if err != nil {
				t.Fatalf("ListPendingInteractions: %v", err)
			}
			ids := interactionMessageIDs(got)
			if len(ids) != len(tc.want) {
				t.Fatalf("ids = %v, want %v", ids, tc.want)
			}
			for i := range ids {
				if ids[i] != tc.want[i] {
					t.Fatalf("ids = %v, want %v", ids, tc.want)
				}
			}
		})
	}
}

// TestListPendingInteractionsReturnsWholeBundleWhenPartiallyAnswered pins the
// bundle contract: the agent stays blocked until EVERY question of a
// clarification is answered, so a bundle with one answered and one pending
// question must come back whole. Returning only the pending row would hand a
// caller a question set smaller than the answer path requires (the live
// clarification request still expects one answer per original question), and
// would disagree with GetInteraction, which resolves the bundle by pending id.
func TestListPendingInteractionsReturnsWholeBundleWhenPartiallyAnswered(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.August, 22, 14, 0, 0, 0, time.UTC)

	seedPendingActionSession(t, repo, "task-partial", "session-partial")
	createPendingActionTurn(t, repo, "task-partial", "session-partial", "turn-partial", base, base)
	createInteractionMessage(t, repo, "clar-answered", "task-partial", "session-partial", "turn-partial",
		models.MessageTypeClarificationRequest, map[string]interface{}{
			"pending_id":     "pending-partial",
			"question_id":    "q1",
			"question_index": 0,
			"status":         string(models.InteractionStatusAnswered),
		}, base)
	createInteractionMessage(t, repo, "clar-pending", "task-partial", "session-partial", "turn-partial",
		models.MessageTypeClarificationRequest, map[string]interface{}{
			"pending_id":     "pending-partial",
			"question_id":    "q2",
			"question_index": 1,
			"status":         string(models.InteractionStatusPending),
		}, base.Add(time.Second))

	// A fully answered bundle on the same turn must stay out entirely.
	createInteractionMessage(t, repo, "clar-done", "task-partial", "session-partial", "turn-partial",
		models.MessageTypeClarificationRequest, map[string]interface{}{
			"pending_id":     "pending-done",
			"question_id":    "q1",
			"question_index": 0,
			"status":         string(models.InteractionStatusAnswered),
		}, base.Add(2*time.Second))

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	ids := interactionMessageIDs(got)
	if len(ids) != 2 {
		t.Fatalf("ids = %v, want the whole partially-answered bundle and nothing else", ids)
	}
	for _, want := range []string{"clar-answered", "clar-pending"} {
		found := false
		for _, id := range ids {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("ids = %v, missing %q from the pending bundle", ids, want)
		}
	}
}

// TestListPendingInteractionsSkipsLifecycleOnlyTurn pins AC-2: a session
// whose newest turn is lifecycle_only (carrying only a non-question message)
// must still report the unanswered clarification bundle sitting on the
// previous turn, agreeing with both the pending-action projection
// (GetPendingActionsBySessionIDs) and the clarification bundle query
// (ListUnresolvedClarificationBundles). Before this fix,
// buildPendingInteractionQuery ranked current_turn by raw
// started_at/created_at/id with no lifecycle exclusion, so the newer
// lifecycle-only turn won current-turn resolution and the bundle on the
// previous turn was never joined into pending_bundles — a false negative.
//
// The clarification turn is completed (not left open) so it ties the
// open-turn-first ranking key with the lifecycle-only turn; only the
// lifecycle exclusion can then rescue it. TestListPendingInteractionsRanksOpenTurnAheadOfNewerCompletedTurn
// pins the open-turn-first ranking key on its own.
func TestListPendingInteractionsSkipsLifecycleOnlyTurn(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.September, 12, 9, 0, 0, 0, time.UTC)

	seedPendingActionSession(t, repo, "task-lifecycle", "session-lifecycle")
	questionCompletedAt := base.Add(30 * time.Second)
	if err := repo.CreateTurn(ctx, &models.Turn{
		ID:            "turn-question",
		TaskSessionID: "session-lifecycle",
		TaskID:        "task-lifecycle",
		StartedAt:     base,
		CreatedAt:     base,
		CompletedAt:   &questionCompletedAt,
	}); err != nil {
		t.Fatalf("CreateTurn(turn-question): %v", err)
	}
	createClarificationBundleMessage(t, repo, "clar-q1", "task-lifecycle", "session-lifecycle", "turn-question", "pending-lifecycle", "q1", base)
	createClarificationBundleMessage(t, repo, "clar-q2", "task-lifecycle", "session-lifecycle", "turn-question", "pending-lifecycle", "q2", base.Add(time.Second))

	lifecycleCompletedAt := base.Add(time.Minute)
	if err := repo.CreateTurn(ctx, &models.Turn{
		ID:            "turn-lifecycle",
		TaskSessionID: "session-lifecycle",
		TaskID:        "task-lifecycle",
		StartedAt:     base.Add(time.Minute),
		CreatedAt:     base.Add(time.Minute),
		CompletedAt:   &lifecycleCompletedAt,
		Metadata:      map[string]interface{}{models.TurnMetaKeyLifecycleOnly: true},
	}); err != nil {
		t.Fatalf("CreateTurn(turn-lifecycle): %v", err)
	}
	createPendingActionMessage(t, repo, "lifecycle-note", "task-lifecycle", "session-lifecycle", "turn-lifecycle",
		models.MessageTypeMessage, "<missing>", base.Add(time.Minute))

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{SessionIDs: []string{"session-lifecycle"}})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	ids := interactionMessageIDs(got)
	if len(ids) != 2 {
		t.Fatalf("ids = %v, want both questions of the bundle stranded behind the lifecycle-only turn", ids)
	}
	for _, want := range []string{"clar-q1", "clar-q2"} {
		found := false
		for _, id := range ids {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("ids = %v, missing %q", ids, want)
		}
	}

	actions, err := repo.GetPendingActionsBySessionIDs(ctx, []string{"session-lifecycle"})
	if err != nil {
		t.Fatalf("GetPendingActionsBySessionIDs: %v", err)
	}
	if _, ok := actions["session-lifecycle"]; !ok {
		t.Fatal("pending-action projection disagrees with the interaction list: session not reported pending")
	}

	bundles, err := repo.ListUnresolvedClarificationBundles(ctx, unscopedOpts(50))
	if err != nil {
		t.Fatalf("ListUnresolvedClarificationBundles: %v", err)
	}
	foundBundle := false
	for _, bundle := range bundles.Bundles {
		if bundle.SessionID == "session-lifecycle" {
			foundBundle = true
		}
	}
	if !foundBundle {
		t.Fatal("bundle query disagrees with the interaction list: session not reported pending")
	}
}

// TestListPendingInteractionsRanksOpenTurnAheadOfNewerCompletedTurn pins the
// other half of currentTurnAuthority's ordering: an open turn (completed_at
// IS NULL) outranks a newer completed turn regardless of started_at. Without
// that open-turn-first key, ranking by raw started_at/created_at/id would
// resolve current_turn to the newer completed turn and strand the open
// turn's clarification bundle exactly as
// TestListPendingInteractionsSkipsLifecycleOnlyTurn strands one behind a
// lifecycle-only turn — but via the ordering axis, not the lifecycle
// predicate.
func TestListPendingInteractionsRanksOpenTurnAheadOfNewerCompletedTurn(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Date(2026, time.September, 12, 9, 0, 0, 0, time.UTC)

	seedPendingActionSession(t, repo, "task-openrace", "session-openrace")
	createPendingActionTurn(t, repo, "task-openrace", "session-openrace", "turn-open-older", base, base)
	createClarificationBundleMessage(t, repo, "clar-open-q1", "task-openrace", "session-openrace", "turn-open-older", "pending-openrace", "q1", base)

	newerCompletedAt := base.Add(2 * time.Minute)
	if err := repo.CreateTurn(ctx, &models.Turn{
		ID:            "turn-completed-newer",
		TaskSessionID: "session-openrace",
		TaskID:        "task-openrace",
		StartedAt:     base.Add(time.Minute),
		CreatedAt:     base.Add(time.Minute),
		CompletedAt:   &newerCompletedAt,
	}); err != nil {
		t.Fatalf("CreateTurn(turn-completed-newer): %v", err)
	}

	got, err := repo.ListPendingInteractions(ctx, models.PendingInteractionFilter{SessionIDs: []string{"session-openrace"}})
	if err != nil {
		t.Fatalf("ListPendingInteractions: %v", err)
	}
	ids := interactionMessageIDs(got)
	if len(ids) != 1 || ids[0] != "clar-open-q1" {
		t.Fatalf("ids = %v, want the still-open older turn ranked as current over the newer completed turn", ids)
	}
}
