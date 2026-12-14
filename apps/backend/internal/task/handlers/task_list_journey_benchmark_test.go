package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	dbutil "github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	tasksqlite "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

const (
	listJourneyTaskCount       = 64
	listJourneySessionCount    = 79
	listJourneyMessagesPerSess = 100
	listJourneyPageSize        = 100
	listJourneyWorkflow        = "wf-list-journey"
	listJourneyWorkspace       = "ws-list-journey"
)

// seedListJourneyFixture builds the plan's 64-task, 79-session, 100-message
// workload over a real repository so both list handlers exercise the actual
// summary projection, session batching and unread lookup.
func seedListJourneyFixture(tb testing.TB) *tasksqlite.Repository {
	tb.Helper()
	dbPath := filepath.Join(tb.TempDir(), "task-list-journey.db")
	dbConn, err := dbutil.OpenSQLite(dbPath)
	if err != nil {
		tb.Fatalf("open sqlite: %v", err)
	}
	db := sqlx.NewDb(dbConn, "sqlite3")
	tb.Cleanup(func() { _ = db.Close() })
	repo, err := tasksqlite.NewWithDB(db, db, nil)
	if err != nil {
		tb.Fatalf("initialize schema: %v", err)
	}
	now := time.Now().UTC()
	tx, err := db.Beginx()
	if err != nil {
		tb.Fatalf("begin fixture: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(tx.Rebind(`
		INSERT INTO workspaces (id, name, owner_id, created_at, updated_at)
		VALUES (?, 'Journey', 'bench', ?, ?)
	`), listJourneyWorkspace, now, now); err != nil {
		tb.Fatalf("insert workspace: %v", err)
	}
	if _, err := tx.Exec(tx.Rebind(`
		INSERT INTO workflows (id, workspace_id, name, created_at, updated_at)
		VALUES (?, ?, 'Journey', ?, ?)
	`), listJourneyWorkflow, listJourneyWorkspace, now, now); err != nil {
		tb.Fatalf("insert workflow: %v", err)
	}
	for i := range listJourneyTaskCount {
		if _, err := tx.Exec(tx.Rebind(`
			INSERT INTO tasks (id, workspace_id, workflow_id, title, state, position, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'TODO', ?, ?, ?)
		`), fmt.Sprintf("journey-task-%02d", i), listJourneyWorkspace, listJourneyWorkflow,
			fmt.Sprintf("Journey task %02d", i), i, now, now); err != nil {
			tb.Fatalf("insert task: %v", err)
		}
	}
	sessionIDs := seedListJourneySessions(tb, tx, now)
	if err := tx.Commit(); err != nil {
		tb.Fatalf("commit fixture: %v", err)
	}
	for i := 0; i < listJourneySessionCount/2; i++ {
		sessionID := sessionIDs[i]
		cursorID := fmt.Sprintf("%s-msg-%03d", sessionID, listJourneyMessagesPerSess-64-1)
		if err := repo.UpdateTaskSessionLastReadMessageID(context.Background(), sessionID, cursorID); err != nil {
			tb.Fatalf("mark cursor: %v", err)
		}
	}
	return repo
}

func seedListJourneySessions(tb testing.TB, tx *sqlx.Tx, now time.Time) []string {
	tb.Helper()
	metadata, err := json.Marshal(map[string]interface{}{"blob": strings.Repeat("m", 4<<10)})
	if err != nil {
		tb.Fatalf("encode metadata: %v", err)
	}
	sessionIDs := make([]string, 0, listJourneySessionCount)
	for i := range listJourneySessionCount {
		sessionID := fmt.Sprintf("journey-sess-%02d", i)
		taskID := fmt.Sprintf("journey-task-%02d", i%listJourneyTaskCount)
		turnID := "journey-turn-" + sessionID
		if _, err := tx.Exec(tx.Rebind(`
			INSERT INTO task_sessions
				(id, queue_incarnation_id, task_id, state, is_primary, started_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?)
		`), sessionID, "journey-inc-"+sessionID, taskID, models.TaskSessionStateWaitingForInput, now, now); err != nil {
			tb.Fatalf("insert session: %v", err)
		}
		if _, err := tx.Exec(tx.Rebind(`
			INSERT INTO task_session_turns (id, task_session_id, task_id, started_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`), turnID, sessionID, taskID, now, now, now); err != nil {
			tb.Fatalf("insert turn: %v", err)
		}
		base := now.Add(time.Duration(i*listJourneyMessagesPerSess) * time.Second)
		for j := range listJourneyMessagesPerSess {
			if _, err := tx.Exec(tx.Rebind(`
				INSERT INTO task_session_messages
					(id, task_session_id, task_id, turn_id, author_type, author_id, content, requests_input, type, metadata, created_at)
				VALUES (?, ?, ?, ?, 'agent', '', 'reply', 0, 'message', ?, ?)
			`), fmt.Sprintf("%s-msg-%03d", sessionID, j), sessionID, taskID, turnID, string(metadata),
				base.Add(time.Duration(j)*time.Second)); err != nil {
				tb.Fatalf("insert message: %v", err)
			}
		}
		sessionIDs = append(sessionIDs, sessionID)
	}
	return sessionIDs
}

// @covers AC-TASKS-INTERACTION-LATENCY-001.2
func BenchmarkTaskListJourney(b *testing.B) {
	repo := seedListJourneyFixture(b)
	log := logger.Default()
	eventBus := bus.NewMemoryEventBus(log)
	b.Cleanup(eventBus.Close)
	svc := service.NewService(service.Repos{
		Workspaces:       repo,
		Tasks:            repo,
		TaskRepos:        repo,
		WorkspaceFolders: repo,
		Workflows:        repo,
		Messages:         repo,
		Turns:            repo,
		Sessions:         repo,
		StatusSummaries:  repo,
		TaskEnvironments: repo,
		Executors:        repo,
		Environments:     repo,
		Reviews:          repo,
	}, eventBus, log, service.RepositoryDiscoveryConfig{})
	h := &TaskHandlers{service: svc, logger: log}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/v1/workflows/:id/tasks", h.httpListTasks)
	router.GET("/api/v1/workspaces/:id/tasks", h.httpListTasksByWorkspace)

	paths := map[string]string{
		"workspace-handler": "/api/v1/workspaces/" + listJourneyWorkspace + "/tasks?view=summary&page_size=100",
		"workflow-handler":  "/api/v1/workflows/" + listJourneyWorkflow + "/tasks?view=summary",
	}
	// Warm the summary projection once so both candidates measure the steady
	// list path rather than lazy repair.
	for _, path := range paths {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			b.Fatalf("warm %s: status %d: %s", path, recorder.Code, recorder.Body.String())
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for name, path := range paths {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				recorder := httptest.NewRecorder()
				router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
				if recorder.Code != http.StatusOK {
					b.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
				}
			}
		})
	}
}
