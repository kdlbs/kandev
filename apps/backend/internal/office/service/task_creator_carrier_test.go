package service_test

// Covers AC-OFFICE-RUN-CAUSATION-001.17/.18: a task created "because of" a
// run must carry that run's causation identity forward so a later run
// queued off the task can inherit causation without re-reading the
// (possibly-gone) creating run row. CreateOfficeTaskAsAgent resolves the
// causingRunID it's given into the carrier metadata set and passes it to
// the TaskCreator; this file proves that resolution end to end through the
// real runs/service seam, and proves the fallback behavior when there is
// nothing to resolve.

import (
	"context"
	"testing"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	officesqlite "github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/service"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
	runsservice "github.com/kdlbs/kandev/apps/backend/internal/runs/service"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// newTestServiceWithRunsServiceAndTaskCreator mirrors
// newTestServiceWithRunsService (run_causation_test.go) but also wires a
// TaskCreator, needed here to observe the metadata CreateOfficeTaskAsAgent
// passes through.
func newTestServiceWithRunsServiceAndTaskCreator(
	t *testing.T, creator service.TaskCreator,
) (*service.Service, *officesqlite.Repository) {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, _, err := settingsstore.Provide(db, db, nil); err != nil {
		t.Fatalf("settings store: %v", err)
	}
	repo, err := officesqlite.NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("new repo: %v", err)
	}
	log := logger.Default()
	svc := service.NewService(service.ServiceOptions{Repo: repo, Logger: log, TaskCreator: creator})
	svc.SetRunsService(runsservice.New(repo.RunsRepository(), nil, log, nil))
	return svc, repo
}

func TestCreateOfficeTaskAsAgent_WithCausingRunID_PersistsCarrier(t *testing.T) {
	mock := &mockTaskCreator{}
	svc, repo := newTestServiceWithRunsServiceAndTaskCreator(t, mock)
	ctx := context.Background()

	agent := makeAgent("worker-1", models.AgentRoleWorker)
	if err := svc.CreateAgentInstance(ctx, agent); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	if _, err := svc.QueueRunWithActor(ctx, agent.ID, "heartbeat", `{}`, "",
		runsmodels.ActorKindUser, "user-1", ""); err != nil {
		t.Fatalf("queue causing run: %v", err)
	}
	runs, err := repo.ListRuns(ctx, "ws-1")
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("want 1 run, got %d", len(runs))
	}
	causingRun := runs[0]

	taskID, err := svc.CreateOfficeTaskAsAgent(
		ctx, agent.ID, "ws-1", "project-1", "agent-assignee", "Build widget", "A description", causingRun.ID, shared.AgentTaskRelations{},
	)
	if err != nil {
		t.Fatalf("CreateOfficeTaskAsAgent: %v", err)
	}
	if taskID == "" {
		t.Error("expected non-empty task ID")
	}
	if len(mock.agentCalls) != 1 {
		t.Fatalf("expected 1 CreateOfficeTaskAsAgent call, got %d", len(mock.agentCalls))
	}
	metadata := mock.agentCalls[0].Metadata
	if metadata == nil {
		t.Fatal("expected non-nil carrier metadata")
	}
	if metadata[taskmodels.MetaKeyOfficeCarrierCausationID] != causingRun.ChainCausationID {
		t.Errorf("carrier causation_id = %v, want %q",
			metadata[taskmodels.MetaKeyOfficeCarrierCausationID], causingRun.ChainCausationID)
	}
	if metadata[taskmodels.MetaKeyOfficeCarrierCausationDepth] != causingRun.CausationDepth {
		t.Errorf("carrier causation_depth = %v, want %v",
			metadata[taskmodels.MetaKeyOfficeCarrierCausationDepth], causingRun.CausationDepth)
	}
	if metadata[taskmodels.MetaKeyOfficeCarrierCreatingRunID] != causingRun.ID {
		t.Errorf("carrier creating_run_id = %v, want %q",
			metadata[taskmodels.MetaKeyOfficeCarrierCreatingRunID], causingRun.ID)
	}
	if metadata[taskmodels.MetaKeyOfficeCarrierHumanRooted] != causingRun.HumanRooted {
		t.Errorf("carrier human_rooted = %v, want %v",
			metadata[taskmodels.MetaKeyOfficeCarrierHumanRooted], causingRun.HumanRooted)
	}
	if metadata[taskmodels.MetaKeyOfficeCarrierRoutineID] != causingRun.RoutineID {
		t.Errorf("carrier routine_id = %v, want %q",
			metadata[taskmodels.MetaKeyOfficeCarrierRoutineID], causingRun.RoutineID)
	}
	if metadata[taskmodels.MetaKeyOfficeCarrierActorKind] != string(runsmodels.ActorKindAgent) {
		t.Errorf("carrier actor_kind = %v, want %q",
			metadata[taskmodels.MetaKeyOfficeCarrierActorKind], runsmodels.ActorKindAgent)
	}
	if metadata[taskmodels.MetaKeyOfficeCarrierActorID] != agent.ID {
		t.Errorf("carrier actor_id = %v, want %q",
			metadata[taskmodels.MetaKeyOfficeCarrierActorID], agent.ID)
	}
}

func TestCreateOfficeTaskAsAgent_EmptyCausingRunID_NoCarrier(t *testing.T) {
	mock := &mockTaskCreator{}
	svc := newTestService(t, service.ServiceOptions{TaskCreator: mock})
	ctx := context.Background()

	taskID, err := svc.CreateOfficeTaskAsAgent(
		ctx, "", "ws-1", "project-1", "agent-assignee", "Build widget", "A description", "", shared.AgentTaskRelations{},
	)
	if err != nil {
		t.Fatalf("CreateOfficeTaskAsAgent: %v", err)
	}
	if taskID == "" {
		t.Error("expected non-empty task ID")
	}
	if len(mock.agentCalls) != 1 {
		t.Fatalf("expected 1 CreateOfficeTaskAsAgent call, got %d", len(mock.agentCalls))
	}
	if mock.agentCalls[0].Metadata != nil {
		t.Errorf("expected nil carrier metadata with no causing run, got %v", mock.agentCalls[0].Metadata)
	}
}

func TestCreateOfficeTaskAsAgent_UnreadableCausingRunID_NoCarrierButTaskCreated(t *testing.T) {
	mock := &mockTaskCreator{}
	svc := newTestService(t, service.ServiceOptions{TaskCreator: mock})
	ctx := context.Background()

	taskID, err := svc.CreateOfficeTaskAsAgent(
		ctx, "", "ws-1", "project-1", "agent-assignee", "Build widget", "A description", "does-not-exist", shared.AgentTaskRelations{},
	)
	if err != nil {
		t.Fatalf("CreateOfficeTaskAsAgent: %v", err)
	}
	if taskID == "" {
		t.Error("expected non-empty task ID; an unreadable causing run must not block task creation")
	}
	if len(mock.agentCalls) != 1 {
		t.Fatalf("expected 1 CreateOfficeTaskAsAgent call, got %d", len(mock.agentCalls))
	}
	if mock.agentCalls[0].Metadata != nil {
		t.Errorf("expected nil carrier metadata for an unreadable causing run, got %v", mock.agentCalls[0].Metadata)
	}
}
