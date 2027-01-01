package sqlite

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

func TestSessionSummaryModelLabelCases(t *testing.T) {
	assertSessionSummaryModelLabelCases(t, newRepoForSessionTests(t))
}

func TestSessionSummaryModelLabelCasesPostgres(t *testing.T) {
	assertSessionSummaryModelLabelCases(t, openPostgresRepo(t))
}

func TestSessionSummaryLastActivityIgnoresLifecycleAndMetadataWrites(t *testing.T) {
	assertSessionSummaryLastActivity(t, newRepoForSessionTests(t))
}

func TestSessionSummaryLastActivityIgnoresLifecycleAndMetadataWritesPostgres(t *testing.T) {
	assertSessionSummaryLastActivity(t, openPostgresRepo(t))
}

func assertSessionSummaryLastActivity(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	const taskID = "task-session-summary-last-activity"
	const sessionID = "session-summary-last-activity"
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, Title: "Session activity"}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	base := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput,
		IsPrimary: true, StartedAt: base, UpdatedAt: base,
	}); err != nil {
		t.Fatalf("create session: %v", err)
	}
	turnStart, turnDone := base.Add(time.Hour), base.Add(2*time.Hour)
	if err := repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-summary-user", TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: turnStart, CompletedAt: &turnDone, CreatedAt: turnStart,
	}); err != nil {
		t.Fatalf("create user turn: %v", err)
	}
	userMessageAt := base.Add(3 * time.Hour)
	if err := repo.CreateMessage(ctx, &models.Message{
		ID: "message-summary-user", TaskID: taskID, TaskSessionID: sessionID,
		TurnID: "turn-summary-user", AuthorType: models.MessageAuthorUser,
		Content: "A user message", CreatedAt: userMessageAt, UpdatedAt: userMessageAt,
	}); err != nil {
		t.Fatalf("create user message: %v", err)
	}
	lifecycleAt := base.Add(6 * time.Hour)
	lifecycleDone := base.Add(7 * time.Hour)
	if err := repo.CreateTurn(ctx, &models.Turn{
		ID: "turn-summary-lifecycle", TaskID: taskID, TaskSessionID: sessionID,
		StartedAt: lifecycleAt, CompletedAt: &lifecycleDone, CreatedAt: lifecycleAt,
		Metadata: map[string]interface{}{models.TurnMetaKeyLifecycleOnly: true},
	}); err != nil {
		t.Fatalf("create lifecycle turn: %v", err)
	}
	assertLastActivityAt := func(want time.Time) {
		t.Helper()
		rows, err := repo.ListTaskSessionSummaryObservations(ctx, taskID)
		if err != nil {
			t.Fatalf("list session summary: %v", err)
		}
		if len(rows) != 1 {
			t.Fatalf("session summary rows = %d, want 1", len(rows))
		}
		activityField := reflect.ValueOf(rows[0]).Elem().FieldByName("LastActivityAt")
		if !activityField.IsValid() {
			t.Fatal("session summary is missing LastActivityAt")
		}
		activity, ok := activityField.Interface().(*time.Time)
		if !ok || activity == nil {
			t.Fatalf("last activity = %#v, want %s", activityField.Interface(), want)
		}
		if !activity.Equal(want) {
			t.Fatalf("last activity = %s, want %s", *activity, want)
		}
	}
	assertLastActivityAt(userMessageAt)
	if _, err := repo.db.ExecContext(ctx, repo.db.Rebind(`UPDATE task_sessions SET metadata = ?, updated_at = ? WHERE id = ?`), `{"name":"renamed"}`, base.Add(9*time.Hour), sessionID); err != nil {
		t.Fatalf("update session metadata: %v", err)
	}
	assertLastActivityAt(userMessageAt)
}

type sessionSummaryModelLabelCase struct {
	name        string
	metadata    map[string]interface{}
	rawMetadata *string
	wantID      string
	wantName    string
}

func sessionSummaryModelLabelCases() []sessionSummaryModelLabelCase {
	catalog := []interface{}{
		map[string]interface{}{"model_id": "model-a", "name": "Model A"},
		map[string]interface{}{"model_id": "model-b", "name": "Model B"},
		map[string]interface{}{"model_id": "model-c", "name": "Model C"},
	}
	empty, null := "", "null"
	return []sessionSummaryModelLabelCase{
		{
			name: "runtime config used when overrides are empty",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "model-a", "models": catalog},
				"runtime_config_overrides":         map[string]interface{}{"model": ""},
				"runtime_config":                   map[string]interface{}{"model": "model-b"},
			},
			wantID: "model-b", wantName: "Model B",
		},
		{
			name: "runtime override takes precedence",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "model-a", "models": catalog},
				"runtime_config_overrides":         map[string]interface{}{"model": "model-b"},
				"runtime_config":                   map[string]interface{}{"model": "model-c"},
			},
			wantID: "model-b", wantName: "Model B",
		},
		{
			name: "current model used without runtime config",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "model-c", "models": catalog},
			},
			wantID: "model-c", wantName: "Model C",
		},
		{
			name: "provider restored ignores local overrides",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-a", "settings_policy": "provider_restored", "models": catalog,
				},
				"runtime_config_overrides": map[string]interface{}{"model": "model-b"},
				"runtime_config":           map[string]interface{}{"model": "model-c"},
			},
			wantID: "model-a", wantName: "Model A",
		},
		{
			name: "model missing from catalog falls back to its ID",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{"current_model_id": "model-z", "models": catalog},
			},
			wantID: "model-z", wantName: "model-z",
		},
		{
			name: "non-array models catalog is ignored",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-a", "models": map[string]interface{}{"model_id": "model-a", "name": "Wrong"},
				},
			},
			wantID: "model-a", wantName: "model-a",
		},
		{
			name: "model known only from config options keeps its name",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-d",
					"config_options": []interface{}{
						map[string]interface{}{
							"id": "model", "category": "model",
							"options": []interface{}{map[string]interface{}{"value": "model-d", "name": "Model D"}},
						},
					},
				},
			},
			wantID: "model-d", wantName: "Model D",
		},
		{
			name: "scalar config entries and options are skipped",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-f",
					"config_options": []interface{}{
						"legacy",
						map[string]interface{}{
							"id": "model", "category": "model",
							"options": []interface{}{"legacy", map[string]interface{}{"value": "model-f", "name": "Model F"}},
						},
					},
				},
			},
			wantID: "model-f", wantName: "Model F",
		},
		{
			name: "scalar config entries without a match fall back to the ID",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-g",
					"config_options":   []interface{}{"legacy", float64(7), nil},
				},
			},
			wantID: "model-g", wantName: "model-g",
		},
		{
			name: "non-array config options are ignored",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-h",
					"config_options": []interface{}{
						map[string]interface{}{"id": "model", "options": "legacy"},
					},
				},
			},
			wantID: "model-h", wantName: "model-h",
		},
		{
			name: "scalar catalog entries are skipped",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-a",
					"models":           []interface{}{"legacy", catalog[0]},
				},
			},
			wantID: "model-a", wantName: "Model A",
		},
		{
			name: "catalog name wins over a config option name",
			metadata: map[string]interface{}{
				models.SessionMetaKeyACPModelState: map[string]interface{}{
					"current_model_id": "model-a",
					"models":           []interface{}{catalog[0]},
					"config_options": []interface{}{
						"legacy",
						map[string]interface{}{
							"category": "model",
							"options":  []interface{}{"legacy", map[string]interface{}{"value": "model-a", "name": "Config A"}},
						},
					},
				},
			},
			wantID: "model-a", wantName: "Model A",
		},
		{name: "empty metadata text has no label", rawMetadata: &empty},
		{name: "null metadata text has no label", rawMetadata: &null},
	}
}

func assertSessionSummaryModelLabelCases(t *testing.T, repo *Repository) {
	t.Helper()
	for _, testCase := range sessionSummaryModelLabelCases() {
		t.Run(testCase.name, func(t *testing.T) {
			taskID := "summary-model-" + t.Name()
			sessionID := taskID + "-session"
			if err := repo.CreateTask(t.Context(), &models.Task{ID: taskID, Title: "Model label"}); err != nil {
				t.Fatalf("create task: %v", err)
			}
			if err := repo.CreateTaskSession(t.Context(), &models.TaskSession{
				ID: sessionID, TaskID: taskID, State: models.TaskSessionStateWaitingForInput, Metadata: testCase.metadata,
			}); err != nil {
				t.Fatalf("create session: %v", err)
			}
			if testCase.rawMetadata != nil {
				if _, err := repo.db.ExecContext(t.Context(), repo.db.Rebind(
					`UPDATE task_sessions SET metadata = ? WHERE id = ?`), *testCase.rawMetadata, sessionID); err != nil {
					t.Fatalf("store raw metadata: %v", err)
				}
			}
			rows, err := repo.ListTaskSessionSummaryObservations(t.Context(), taskID)
			if err != nil {
				t.Fatalf("list summary observations: %v", err)
			}
			if len(rows) != 1 {
				t.Fatalf("summary rows = %d, want 1", len(rows))
			}
			label, _ := rows[0].Metadata[models.SessionMetaKeyACPModelState].(map[string]interface{})
			if testCase.wantID == "" {
				if label != nil {
					t.Fatalf("model label = %#v, want none", label)
				}
				return
			}
			want := models.SessionModelLabelMetadata(testCase.wantID, testCase.wantName)
			if label["current_model_id"] != want["current_model_id"] {
				t.Fatalf("model label = %#v, want %#v", label, want)
			}
			gotModels, _ := label["models"].([]interface{})
			if len(gotModels) != 1 || gotModels[0].(map[string]interface{})["name"] != testCase.wantName {
				t.Fatalf("model label = %#v, want name %q", label, testCase.wantName)
			}
		})
	}
}
