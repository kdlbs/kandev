package projects

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	_ "github.com/mattn/go-sqlite3"
)

const lifecycleSchema = `
CREATE TABLE agent_projects (
	id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL, name TEXT NOT NULL,
	repository_ids TEXT NOT NULL, primary_repository_id TEXT NOT NULL,
	coordinator_profile_id TEXT NOT NULL, economy_profile_id TEXT NOT NULL,
	frontier_profile_id TEXT NOT NULL, executor_profile_id TEXT NOT NULL,
	main_task_id TEXT NOT NULL DEFAULT '', request_key TEXT NOT NULL DEFAULT '',
	delegation_mode TEXT NOT NULL DEFAULT 'advisory', next_event_seq BIGINT NOT NULL DEFAULT 0,
	revision BIGINT NOT NULL DEFAULT 1, archived_at TIMESTAMP,
	created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL
);
CREATE UNIQUE INDEX idx_agent_projects_request_key ON agent_projects(workspace_id, request_key) WHERE request_key != '';
CREATE TABLE tasks (
	id TEXT PRIMARY KEY, workspace_id TEXT, workflow_id TEXT, workflow_step_id TEXT,
	title TEXT, parent_id TEXT, origin TEXT, agent_project_id TEXT,
	agent_project_tier TEXT, agent_project_profile_id TEXT,
	state TEXT, archived_at TIMESTAMP, created_at TIMESTAMP, updated_at TIMESTAMP
);
CREATE TABLE task_sessions (id TEXT PRIMARY KEY, task_id TEXT NOT NULL, state TEXT NOT NULL);
CREATE TABLE project_worker_reviews (
	worker_task_id TEXT PRIMARY KEY, project_id TEXT NOT NULL,
	generation BIGINT NOT NULL DEFAULT 1, auto_archive BOOLEAN NOT NULL DEFAULT FALSE,
	state TEXT NOT NULL DEFAULT 'working', latest_report_id TEXT NOT NULL DEFAULT '',
	blocked_reason TEXT NOT NULL DEFAULT '', cleanup_epoch BIGINT NOT NULL DEFAULT 0,
	updated_at BIGINT NOT NULL DEFAULT 0
);
CREATE TABLE project_worker_reports (
	id TEXT PRIMARY KEY, worker_task_id TEXT NOT NULL, project_id TEXT NOT NULL,
	generation BIGINT NOT NULL, turn_id TEXT NOT NULL, submission_id TEXT NOT NULL,
	summary TEXT NOT NULL, artifacts_json TEXT NOT NULL DEFAULT '[]', created_at BIGINT NOT NULL,
	UNIQUE (worker_task_id, generation, submission_id)
);
CREATE TABLE project_worker_events (
	id TEXT PRIMARY KEY, project_id TEXT NOT NULL, seq BIGINT NOT NULL,
	session_id TEXT NOT NULL DEFAULT '', incarnation TEXT NOT NULL DEFAULT '',
	kind TEXT NOT NULL, source_id TEXT NOT NULL, delivery TEXT NOT NULL DEFAULT 'pending',
	attempts BIGINT NOT NULL DEFAULT 0, last_error TEXT NOT NULL DEFAULT '',
	payload_json TEXT NOT NULL DEFAULT '{}', created_at BIGINT NOT NULL, updated_at BIGINT NOT NULL,
	UNIQUE (project_id, seq), UNIQUE (kind, source_id)
);
CREATE TABLE project_queue_receipts (
	event_id TEXT PRIMARY KEY, message_id TEXT UNIQUE, consumed_at BIGINT
);
CREATE TABLE project_worker_actions (
	worker_task_id TEXT NOT NULL, request_id TEXT NOT NULL, payload_hash TEXT NOT NULL,
	result_json TEXT NOT NULL, created_at BIGINT NOT NULL,
	PRIMARY KEY (worker_task_id, request_id)
);
CREATE TABLE project_worker_handoffs (
	report_id TEXT PRIMARY KEY, project_id TEXT NOT NULL, worker_task_id TEXT NOT NULL,
	generation BIGINT NOT NULL, summary TEXT NOT NULL, artifacts_json TEXT NOT NULL DEFAULT '[]',
	accepted_at BIGINT NOT NULL, archive_state TEXT NOT NULL DEFAULT 'pending',
	UNIQUE (worker_task_id, generation)
);`

type lifecycleProfileReader struct {
	mu       sync.Mutex
	profiles map[string]*settingsmodels.AgentProfile
}

func (r *lifecycleProfileReader) GetAgentProfile(_ context.Context, id string) (*settingsmodels.AgentProfile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if profile, ok := r.profiles[id]; ok {
		copied := *profile
		copied.CLIFlags = append([]settingsmodels.CLIFlag(nil), profile.CLIFlags...)
		return &copied, nil
	}
	return &settingsmodels.AgentProfile{
		ID: id, AgentID: "copilot-acp", WorkspaceID: "workspace-1", Enabled: true,
		CLIPassthrough: false,
	}, nil
}

func (r *lifecycleProfileReader) set(profile *settingsmodels.AgentProfile) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.profiles == nil {
		r.profiles = map[string]*settingsmodels.AgentProfile{}
	}
	r.profiles[profile.ID] = profile
}

type lifecycleTasksStub struct {
	mu         sync.Mutex
	db         *sqlx.DB
	tasks      map[string]*models.Task
	sessions   map[string]*models.TaskSession
	turns      map[string]*models.Turn
	messages   map[string]*models.Message
	workspaces map[string][]taskservice.ProjectWorkerArchiveWorkspace
	pending    map[string]bool
	createErr  error
}

func (s *lifecycleTasksStub) AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error {
	return nil
}

func (s *lifecycleTasksStub) GetWorkspace(context.Context, string) (*models.Workspace, error) {
	executorID := "executor-local"
	return &models.Workspace{ID: "workspace-1", DefaultExecutorID: &executorID}, nil
}

func (s *lifecycleTasksStub) GetRepository(_ context.Context, id string) (*models.Repository, error) {
	return &models.Repository{
		ID: id, WorkspaceID: "workspace-1", Name: id, SourceType: "github",
		ProviderOwner: "acme", ProviderName: id, DefaultBranch: "main",
		RemoteURL: "https://github.com/acme/" + id + ".git",
	}, nil
}

func (s *lifecycleTasksStub) ListBranches(context.Context, string, string) ([]taskservice.Branch, error) {
	return []taskservice.Branch{{Name: "main", Type: "remote"}}, nil
}

func (s *lifecycleTasksStub) GetExecutorProfile(context.Context, string) (*models.ExecutorProfile, error) {
	return &models.ExecutorProfile{ID: "executor-profile", ExecutorID: "executor-local"}, nil
}

func (s *lifecycleTasksStub) ListExecutorProfiles(_ context.Context, executorID string) ([]*models.ExecutorProfile, error) {
	profileID := "executor-profile"
	if executorID != "executor-local" {
		profileID = executorID + "-profile"
	}
	return []*models.ExecutorProfile{{ID: profileID, ExecutorID: executorID}}, nil
}

func (s *lifecycleTasksStub) GetExecutor(_ context.Context, id string) (*models.Executor, error) {
	return &models.Executor{ID: id, Type: models.ExecutorTypeWorktree, Status: models.ExecutorStatusActive}, nil
}

func (s *lifecycleTasksStub) CreateAgentProjectTask(ctx context.Context, req *taskservice.CreateTaskRequest) (taskservice.CreateTaskResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.createErr != nil {
		return taskservice.CreateTaskResult{}, s.createErr
	}
	task := &models.Task{
		ID: uuid.NewString(), WorkspaceID: req.WorkspaceID, Title: req.Title,
		ParentID: req.ParentID, AgentProjectID: req.AgentProjectID,
		AgentProjectTier: req.AgentProjectTier, AgentProjectProfileID: req.AgentProjectProfileID,
		Origin: models.TaskOriginAgentProject, Autopilot: req.Autopilot,
		State: v1.TaskStateCreated, UpdatedAt: time.Now().UTC(),
	}
	if s.tasks == nil {
		s.tasks = map[string]*models.Task{}
	}
	s.tasks[task.ID] = task
	if s.db != nil {
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO tasks (id, workspace_id, workflow_id, workflow_step_id, title, parent_id, origin,
				agent_project_id, agent_project_tier, agent_project_profile_id, state, created_at, updated_at)
			VALUES (?, ?, '', '', ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, task.ID, task.WorkspaceID, task.Title, task.ParentID, task.Origin,
			task.AgentProjectID, task.AgentProjectTier, task.AgentProjectProfileID,
			string(task.State), time.Now().UTC(), task.UpdatedAt)
		if err != nil {
			return taskservice.CreateTaskResult{}, err
		}
	}
	return taskservice.CreateTaskResult{Task: task}, nil
}

func (s *lifecycleTasksStub) GetTask(_ context.Context, id string) (*models.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if task := s.tasks[id]; task != nil {
		copied := *task
		return &copied, nil
	}
	return nil, taskrepo.ErrTaskNotFound
}

func (s *lifecycleTasksStub) GetTaskSession(_ context.Context, id string) (*models.TaskSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if session := s.sessions[id]; session != nil {
		copied := *session
		return &copied, nil
	}
	return nil, errors.New("session not found")
}

func (s *lifecycleTasksStub) GetPrimarySession(ctx context.Context, taskID string) (*models.TaskSession, error) {
	s.mu.Lock()
	for _, session := range s.sessions {
		if session != nil && session.TaskID == taskID && session.IsPrimary {
			copied := *session
			s.mu.Unlock()
			return &copied, nil
		}
	}
	s.mu.Unlock()
	session := &models.TaskSession{
		ID: "primary-" + taskID, TaskID: taskID, QueueIncarnationID: "inc-" + taskID,
		IsPrimary: true, State: models.TaskSessionStateWaitingForInput, UpdatedAt: time.Now().UTC(),
	}
	s.mu.Lock()
	if s.sessions == nil {
		s.sessions = map[string]*models.TaskSession{}
	}
	s.sessions[session.ID] = session
	s.mu.Unlock()
	return session, nil
}

func (s *lifecycleTasksStub) ListTaskSessions(_ context.Context, taskID string) ([]*models.TaskSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*models.TaskSession, 0)
	for _, session := range s.sessions {
		if session != nil && session.TaskID == taskID {
			copied := *session
			result = append(result, &copied)
		}
	}
	return result, nil
}

func (s *lifecycleTasksStub) GetLastAgentMessage(context.Context, string) (string, error) {
	return "", nil
}

func (s *lifecycleTasksStub) GetMessage(_ context.Context, id string) (*models.Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if message := s.messages[id]; message != nil {
		copied := *message
		copied.Metadata = map[string]interface{}{}
		for k, v := range message.Metadata {
			copied.Metadata[k] = v
		}
		return &copied, nil
	}
	return nil, errors.New("message not found")
}

func (s *lifecycleTasksStub) UpdateMessage(_ context.Context, message *models.Message) error {
	if message == nil {
		return errors.New("message is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.messages[message.ID] == nil {
		return errors.New("message not found")
	}
	copied := *message
	copied.Metadata = make(map[string]interface{}, len(message.Metadata))
	for key, value := range message.Metadata {
		copied.Metadata[key] = value
	}
	s.messages[message.ID] = &copied
	return nil
}

func (s *lifecycleTasksStub) GetTurn(_ context.Context, id string) (*models.Turn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if turn := s.turns[id]; turn != nil {
		copied := *turn
		return &copied, nil
	}
	return nil, errors.New("turn not found")
}

func (s *lifecycleTasksStub) GetActiveTurn(_ context.Context, sessionID string) (*models.Turn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, turn := range s.turns {
		if turn != nil && turn.TaskSessionID == sessionID && turn.CompletedAt == nil {
			copied := *turn
			return &copied, nil
		}
	}
	return nil, nil
}

func (s *lifecycleTasksStub) ProjectWorkerHasPendingInput(_ context.Context, taskID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending[taskID], nil
}

func (s *lifecycleTasksStub) ProjectWorkerArchiveWorkspaces(_ context.Context, taskID string) ([]taskservice.ProjectWorkerArchiveWorkspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]taskservice.ProjectWorkerArchiveWorkspace(nil), s.workspaces[taskID]...), nil
}

type workerStarterStub struct {
	mu      sync.Mutex
	started map[string]string
	err     error
}

func (s *workerStarterStub) StartAgentProjectWorker(_ context.Context, taskID, _, _, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	if s.started == nil {
		s.started = map[string]string{}
	}
	s.started[taskID] = taskID
	return nil
}

type projectDeliveryQueueStub struct {
	mu           sync.Mutex
	service      *Service
	manual       bool
	barrier      bool
	failNext     error
	queue        []queuedProjectEvent
	messages     map[string]bool
	content      map[string]string
	metadata     map[string]map[string]interface{}
	newCalls     int
	drainCalls   int
	delivered    []string
	consumed     []string
	failOnDrain  error
	blockedEvent string
}

type queuedProjectEvent struct {
	id, taskID, sessionID, content string
}

func newProjectDeliveryQueueStub() *projectDeliveryQueueStub {
	return &projectDeliveryQueueStub{
		messages: map[string]bool{}, content: map[string]string{},
		metadata: map[string]map[string]interface{}{},
	}
}

func (q *projectDeliveryQueueStub) QueueProjectEvent(
	_ context.Context, taskID, sessionID, eventID, content string, metadata map[string]interface{},
) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.failNext != nil {
		err := q.failNext
		q.failNext = nil
		return "", err
	}
	if q.messages[eventID] {
		return eventID, nil
	}
	q.messages[eventID] = true
	q.content[eventID] = content
	q.metadata[eventID] = metadata
	q.queue = append(q.queue, queuedProjectEvent{id: eventID, taskID: taskID, sessionID: sessionID, content: content})
	q.newCalls++
	return eventID, nil
}

func (q *projectDeliveryQueueStub) DrainProjectAutoRun(ctx context.Context, sessionID string) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.drainCalls++
	if q.failOnDrain != nil {
		return false, q.failOnDrain
	}
	if q.manual || q.barrier || len(q.queue) == 0 {
		return false, nil
	}
	next := q.queue[0]
	if next.id == q.blockedEvent {
		return false, nil
	}
	q.queue = q.queue[1:]
	delete(q.messages, next.id)
	q.delivered = append(q.delivered, next.id)
	q.consumed = append(q.consumed, next.id)
	if q.service != nil {
		_ = q.service.MarkProjectQueueConsumed(ctx, next.id, next.id)
	}
	return true, nil
}

type workerMessengerStub struct {
	beforePrompt func()
	mu           sync.Mutex
	messages     []string
	queueIDs     []string
	drainCalls   int
	err          error
}

func (m *workerMessengerStub) QueueProjectWorkerMessage(
	_ context.Context, _, _, clientQueueID, message string, _ map[string]interface{},
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queueIDs = append(m.queueIDs, clientQueueID)
	if m.err != nil {
		return m.err
	}
	m.messages = append(m.messages, message)
	return nil
}

func (m *workerMessengerStub) DrainProjectWorkerMessage(context.Context, string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.drainCalls++
	return nil
}

func (m *workerMessengerStub) MessageProjectWorker(
	_ context.Context, _, _, message string, _ map[string]interface{},
) (string, error) {
	if m.beforePrompt != nil {
		m.beforePrompt()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return "", m.err
	}
	m.messages = append(m.messages, message)
	return "queued", nil
}

type coordinatorModeSwitcherStub struct {
	fenced bool

	mu       sync.Mutex
	busy     bool
	busyErr  error
	prepErr  error
	prepared []string
}

func (s *coordinatorModeSwitcherStub) FenceCoordinatorSessions(context.Context, string) (func(), error) {
	s.fenced = true
	return func() { s.fenced = false }, nil
}

func (s *coordinatorModeSwitcherStub) CoordinatorBusyOrPending(context.Context, string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy, s.busyErr
}

func (s *coordinatorModeSwitcherStub) PrepareCoordinatorModeChange(_ context.Context, taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.fenced {
		return errors.New("coordinator mode change was not fenced")
	}
	if s.prepErr != nil {
		return s.prepErr
	}
	s.prepared = append(s.prepared, taskID)
	return nil
}

type lifecycleCoordinatorStub struct {
	mu             sync.Mutex
	tasks          *lifecycleTasksStub
	archiveCalls   []taskservice.ProjectWorkerArchiveGuard
	projectArchive int
	projectRestore int
	projectDelete  int
	archiveErr     error
	postCommitErr  error
}

func (s *lifecycleCoordinatorStub) SetAgentProjectActionAuthorizer(func(context.Context, string, string) error) {
}

func (s *lifecycleCoordinatorStub) ArchiveAgentProjectTree(_ context.Context, projectID, rootID string) (*taskservice.CascadeOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projectArchive++
	s.tasks.mu.Lock()
	defer s.tasks.mu.Unlock()
	now := time.Now().UTC()
	for _, task := range s.tasks.tasks {
		if task != nil && task.AgentProjectID == projectID {
			stamp := now
			task.ArchivedAt = &stamp
		}
	}
	if root := s.tasks.tasks[rootID]; root != nil && root.ArchivedAt == nil {
		stamp := now
		root.ArchivedAt = &stamp
	}
	return &taskservice.CascadeOutcome{}, nil
}

func (s *lifecycleCoordinatorStub) UnarchiveAgentProjectTree(_ context.Context, projectID, _ string) (*taskservice.CascadeOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projectRestore++
	s.tasks.mu.Lock()
	defer s.tasks.mu.Unlock()
	for _, task := range s.tasks.tasks {
		if task != nil && task.AgentProjectID == projectID {
			task.ArchivedAt = nil
		}
	}
	return &taskservice.CascadeOutcome{}, nil
}

func (s *lifecycleCoordinatorStub) DeleteAgentProjectTree(_ context.Context, projectID, _ string, _ taskservice.DeleteTaskOptions) (*taskservice.CascadeOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projectDelete++
	s.tasks.mu.Lock()
	defer s.tasks.mu.Unlock()
	for id, task := range s.tasks.tasks {
		if task != nil && task.AgentProjectID == projectID {
			delete(s.tasks.tasks, id)
		}
	}
	return &taskservice.CascadeOutcome{}, nil
}

func (s *lifecycleCoordinatorStub) ArchiveAgentProjectWorkerLeaf(
	ctx context.Context,
	guard taskservice.ProjectWorkerArchiveGuard,
	preflight func(context.Context) error,
) (*taskservice.CascadeOutcome, error) {
	if s.archiveErr != nil {
		return nil, s.archiveErr
	}
	if preflight == nil {
		return nil, errors.New("project worker archive preflight is required")
	}
	if err := preflight(ctx); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.archiveCalls = append(s.archiveCalls, guard)
	s.tasks.mu.Lock()
	defer s.tasks.mu.Unlock()
	task := s.tasks.tasks[guard.TaskID]
	if task == nil || task.ArchivedAt != nil || task.AgentProjectID != guard.ProjectID ||
		task.ParentID != guard.ParentID || task.WorkspaceID != guard.WorkspaceID ||
		task.WorkflowID != "" || task.WorkflowStepID != "" {
		return nil, taskrepo.ErrTaskNotFound
	}
	for _, child := range s.tasks.tasks {
		if child != nil && child.ParentID == task.ID {
			return nil, ErrCleanupBlocked
		}
	}
	now := time.Now().UTC()
	task.ArchivedAt = &now
	return &taskservice.CascadeOutcome{CascadeID: "cascade-1", ArchivedTaskIDs: []string{task.ID}}, s.postCommitErr
}

type workerLifecycleFixture struct {
	t           *testing.T
	db          *sqlx.DB
	service     *Service
	tasks       *lifecycleTasksStub
	profiles    *lifecycleProfileReader
	lifecycle   *lifecycleCoordinatorStub
	queue       *projectDeliveryQueueStub
	messenger   *workerMessengerStub
	switcher    *coordinatorModeSwitcherStub
	starter     *workerStarterStub
	contextRoot string
	changes     []map[string]interface{}
}

func newWorkerLifecycleFixture(t *testing.T) *workerLifecycleFixture {
	t.Helper()
	db, err := sqlx.Open("sqlite3", filepath.Join(t.TempDir(), "projects.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(lifecycleSchema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	f := &workerLifecycleFixture{
		t: t, db: db, contextRoot: filepath.Join(t.TempDir(), "agent-projects"),
		profiles:  &lifecycleProfileReader{},
		queue:     newProjectDeliveryQueueStub(),
		messenger: &workerMessengerStub{},
		switcher:  &coordinatorModeSwitcherStub{},
		starter:   &workerStarterStub{},
	}
	f.tasks = &lifecycleTasksStub{
		db: db, tasks: map[string]*models.Task{}, sessions: map[string]*models.TaskSession{},
		turns: map[string]*models.Turn{}, messages: map[string]*models.Message{},
		workspaces: map[string][]taskservice.ProjectWorkerArchiveWorkspace{}, pending: map[string]bool{},
	}
	f.lifecycle = &lifecycleCoordinatorStub{tasks: f.tasks}
	f.service = f.newService()
	return f
}

func (f *workerLifecycleFixture) newService() *Service {
	svc := NewService(NewStore(f.db), f.tasks, f.profiles, true)
	svc.SetProjectWorkspaceProfileSupportChecker(func(context.Context, string) bool { return true })
	svc.SetContextStore(NewContextStore(f.contextRoot))
	svc.SetTaskLifecycleCoordinator(f.lifecycle)
	svc.SetWorkerStarter(f.starter)
	svc.SetDeliveryQueue(f.queue)
	svc.SetWorkerMessenger(f.messenger)
	svc.SetCoordinatorModeSwitcher(f.switcher)
	svc.SetChangeBroadcaster(func(workspaceID string, payload map[string]interface{}) {
		f.changes = append(f.changes, payload)
	})
	f.queue.service = svc
	return svc
}

func (f *workerLifecycleFixture) createRequest(mode string) CreateRequest {
	return CreateRequest{
		DelegationMode: mode, WorkspaceID: "workspace-1", Name: "Lifecycle project",
		RepositoryIDs: []string{"repo-1"}, PrimaryRepositoryID: "repo-1",
		CoordinatorProfileID: "coordinator-profile", EconomyProfileID: "economy-profile",
		FrontierProfileID: "frontier-profile", RequestKey: uuid.NewString(),
	}
}

func (f *workerLifecycleFixture) createProject(t *testing.T, mode string) *ProjectView {
	t.Helper()
	project, err := f.service.Create(context.Background(), f.createRequest(mode))
	if err != nil {
		t.Fatalf("Create project: %v", err)
	}
	return project
}

func (f *workerLifecycleFixture) createWorker(t *testing.T, coordinatorTaskID string, req CreateWorkerRequest) *WorkerView {
	t.Helper()
	if req.Tier == "" {
		req.Tier = models.AgentProjectTierEconomy
	}
	if req.Title == "" {
		req.Title = "Worker"
	}
	if req.Prompt == "" {
		req.Prompt = "Do the work"
	}
	worker, err := f.service.CreateWorker(context.Background(), coordinatorTaskID, req)
	if err != nil {
		t.Fatalf("CreateWorker: %v", err)
	}
	task, err := f.tasks.GetTask(context.Background(), worker.WorkerTaskID)
	if err != nil {
		t.Fatalf("GetTask after CreateWorker: %v", err)
	}
	if task.Autopilot {
		t.Fatal("project worker was created with Autopilot enabled")
	}
	return worker
}

func (f *workerLifecycleFixture) addWorkerSession(workerID string, state models.TaskSessionState) *models.TaskSession {
	session := &models.TaskSession{
		ID: "session-" + uuid.NewString(), TaskID: workerID, QueueIncarnationID: "inc-" + uuid.NewString(),
		IsPrimary: true, State: state, UpdatedAt: time.Now().UTC(),
	}
	f.tasks.mu.Lock()
	f.tasks.sessions[session.ID] = session
	f.tasks.mu.Unlock()
	return session
}

func (f *workerLifecycleFixture) startTurn(workerID, sessionID, turnID string) *models.Turn {
	turn := &models.Turn{
		ID: turnID, TaskSessionID: sessionID, TaskID: workerID, StartedAt: time.Now().UTC(),
	}
	f.tasks.mu.Lock()
	f.tasks.turns[turn.ID] = turn
	f.tasks.mu.Unlock()
	return turn
}

func (f *workerLifecycleFixture) completeTurn(turnID string, metadata map[string]interface{}) {
	f.tasks.mu.Lock()
	defer f.tasks.mu.Unlock()
	turn := f.tasks.turns[turnID]
	if turn == nil {
		f.t.Fatalf("turn %s not found", turnID)
	}
	now := time.Now().UTC()
	turn.CompletedAt = &now
	turn.Metadata = metadata
}

func (f *workerLifecycleFixture) submitAndReadyReport(
	t *testing.T, workerID, sessionID, turnID, submissionID, summary string, artifacts []string,
) *WorkerReportResult {
	t.Helper()
	f.startTurn(workerID, sessionID, turnID)
	result, err := f.service.SubmitWorkerReport(context.Background(), workerID, sessionID, WorkerReportRequest{
		SubmissionID: submissionID, Summary: summary, Artifacts: artifacts,
	})
	if err != nil {
		t.Fatalf("SubmitWorkerReport: %v", err)
	}
	f.completeTurn(turnID, nil)
	if err := f.service.MarkWorkerReportReady(context.Background(), sessionID, turnID); err != nil {
		t.Fatalf("MarkWorkerReportReady: %v", err)
	}
	return result
}

func (f *workerLifecycleFixture) markWorkerSession(workerID string, sessionID string, state models.TaskSessionState) {
	f.tasks.mu.Lock()
	defer f.tasks.mu.Unlock()
	if session := f.tasks.sessions[sessionID]; session != nil {
		session.State = state
		session.UpdatedAt = time.Now().UTC()
	}
}

func (f *workerLifecycleFixture) setPendingInput(workerID string, pending bool) {
	f.tasks.mu.Lock()
	defer f.tasks.mu.Unlock()
	f.tasks.pending[workerID] = pending
}

func (f *workerLifecycleFixture) addQuestionMessage(message *models.Message) {
	f.tasks.mu.Lock()
	defer f.tasks.mu.Unlock()
	f.tasks.messages[message.ID] = message
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
	)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, string(output))
	}
	return strings.TrimSpace(string(output))
}

// makePublishedClone creates a clean owned checkout whose HEAD and local refs
// are reachable from its authorized bare origin remote.
func makePublishedClone(t *testing.T) (checkoutPath, remoteURL, sourcePath string) {
	t.Helper()
	root := t.TempDir()
	remote := filepath.Join(root, "origin.git")
	source := filepath.Join(root, "source")
	checkout := filepath.Join(root, "checkout")
	if err := os.MkdirAll(remote, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, remote, "init", "--bare", "--initial-branch=main")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, source, "init", "--initial-branch=main")
	runGit(t, source, "config", "user.name", "Test")
	runGit(t, source, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, source, "add", "README.md")
	runGit(t, source, "commit", "-m", "initial")
	runGit(t, source, "remote", "add", "origin", remote)
	runGit(t, source, "push", "-u", "origin", "main")
	runGit(t, root, "clone", remote, checkout)
	runGit(t, checkout, "config", "user.name", "Test")
	runGit(t, checkout, "config", "user.email", "test@example.com")
	return checkout, remote, source
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return fmt.Sprintf("%x", data)
}
