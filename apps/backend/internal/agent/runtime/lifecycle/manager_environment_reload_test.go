package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// rotatingSecretStore reveals one global secret and reports a value revision
// for it. onReveal runs after the value is read, so a test can rotate the
// secret between the revision read and the restart.
type rotatingSecretStore struct {
	secrets.SecretStore
	mu       sync.Mutex
	value    string
	revision string
	onReveal func(*rotatingSecretStore)
}

func (s *rotatingSecretStore) Get(_ context.Context, id string) (*secrets.Secret, error) {
	return &secrets.Secret{ID: id, Scope: secrets.ScopeGlobal}, nil
}

func (s *rotatingSecretStore) Reveal(context.Context, string) (string, error) {
	s.mu.Lock()
	value, hook := s.value, s.onReveal
	s.mu.Unlock()
	if hook != nil {
		hook(s)
	}
	return value, nil
}

func (s *rotatingSecretStore) ValueRevisions(_ context.Context, ids []string) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make(map[string]string, len(ids))
	for _, id := range ids {
		result[id] = s.revision
	}
	return result, nil
}

func (s *rotatingSecretStore) rotate(value, revision string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value, s.revision = value, revision
}

type environmentReloadFixture struct {
	mgr       *Manager
	mock      *restartMockAgentctlServer
	profile   *models.ExecutorProfile
	secrets   *rotatingSecretStore
	records   *memoryLaunchEnvironmentStore
	execution *AgentExecution
}

// newEnvironmentReloadFixture starts a worktree execution whose launch record
// covers REGION=eu, OLD_FLAG=1, and API_TOKEN from a global secret.
func newEnvironmentReloadFixture(t *testing.T) *environmentReloadFixture {
	t.Helper()
	mgr := newTestManager(t)
	profile := &models.ExecutorProfile{ID: "executor-profile", EnvVars: []models.ProfileEnvVar{
		{Key: "REGION", Value: "eu"}, {Key: "OLD_FLAG", Value: "1"}, {Key: "API_TOKEN", SecretID: "secret-1"},
	}}
	mgr.SetExecutorProfileReader(&recoveryEnvironmentReader{
		fakeExecutorProfileReader: fakeExecutorProfileReader{
			task:     &models.Task{ID: "task-1", WorkspaceID: "ws-1"},
			session:  &models.TaskSession{ID: "session-1", TaskID: "task-1", ExecutorProfileID: profile.ID},
			profiles: map[string]*models.ExecutorProfile{profile.ID: profile},
		},
	})
	store := &rotatingSecretStore{value: "token-1", revision: "r1"}
	mgr.secretStore = store
	records := &memoryLaunchEnvironmentStore{
		records: map[string][]byte{}, currentExecutionIDs: map[string]string{"session-1": "exec-1"},
	}
	mgr.SetLaunchEnvironmentRecordStore(records)
	mgr.runningWriter = &captureExecutorRunningWriter{prior: &models.ExecutorRunning{
		SessionID: "session-1", TaskID: "task-1", AgentExecutionID: "exec-1",
	}}
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsSessionLoad = true
	mock.supportsUnsetEnv = true
	mock.newModelState = restartDefaultModelState()
	client := createTestClient(t, mock.server.URL)
	t.Cleanup(client.Close)
	initializeAgent(t, client)
	execution := &AgentExecution{
		ID: "exec-1", TaskID: "task-1", SessionID: "session-1", WorkspaceID: "ws-1", TaskEnvironmentID: "env-1",
		ExecutorType: string(models.ExecutorTypeWorktree), AgentProfileID: "profile-1",
		AgentCommand: "auggie --model test", Status: v1.AgentStatusReady, WorkspacePath: "/workspace",
		agentctl: client, promptDoneCh: make(chan PromptCompletionSignal, 1),
	}
	execution.setACPSessionID("acp-conversation")
	execution.setSessionInitialized(true)
	if err := mgr.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	f := &environmentReloadFixture{mgr: mgr, mock: mock, profile: profile, secrets: store, records: records, execution: execution}
	f.recordLaunch(t)
	return f
}

// recordLaunch stores the record and runtime environment a launch with the
// current settings would produce.
func (f *environmentReloadFixture) recordLaunch(t *testing.T) {
	t.Helper()
	preparation, err := f.mgr.prepareEnvironmentForReload(context.Background(), f.execution)
	if err != nil {
		t.Fatalf("prepare launch environment: %v", err)
	}
	f.execution.setRuntimeEnvironment(preparation.env)
	if !f.mgr.persistLaunchEnvironmentRecord(context.Background(), f.execution, preparation.launchRecord) {
		t.Fatal("launch record was not stored")
	}
}

func (f *environmentReloadFixture) storedRecord(t *testing.T) runtimeenv.LaunchRecord {
	t.Helper()
	var record runtimeenv.LaunchRecord
	if err := json.Unmarshal(f.records.records["session-1"], &record); err != nil {
		t.Fatalf("decode record: %v", err)
	}
	return record
}

// pendingChanges compares the stored record with the current executor
// profile definitions, as the freshness check does.
func (f *environmentReloadFixture) pendingChanges(t *testing.T) []runtimeenv.KeyChange {
	t.Helper()
	record := f.storedRecord(t)
	definitions := executorProfileEnvironmentDefinitionsFromProfile(f.profile)
	revisions, err := f.secrets.ValueRevisions(context.Background(), []string{"secret-1"})
	if err != nil {
		t.Fatalf("revisions: %v", err)
	}
	return runtimeenv.DiffLaunchRecord(record, definitions, func(definition runtimeenv.Definition) string {
		return revisions[definition.SecretID]
	})
}

// initializeAgent negotiates the agent's capabilities, including
// conversation restore, as a running agent has.
func initializeAgent(t *testing.T, client *agentctl.Client) {
	t.Helper()
	ctx := reloadContext(t)
	if err := client.StreamUpdates(ctx, func(agentctl.AgentEvent) {}, nil, nil); err != nil {
		t.Fatalf("stream updates: %v", err)
	}
	if _, err := client.Initialize(ctx, "kandev", "test"); err != nil {
		t.Fatalf("initialize: %v", err)
	}
}

func reloadContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestReloadRemovesUnselectedKeys(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	t.Setenv("OLD_FLAG", "host-value")
	f.profile.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}, {Key: "API_TOKEN", SecretID: "secret-1"}}
	f.secrets.rotate("token-2", "r2")

	if err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1"); err != nil {
		t.Fatalf("ReloadAgentEnvironment: %v", err)
	}

	if got := f.mock.configuredEnv["REGION"]; got != "us" {
		t.Fatalf("configured REGION = %q, want us", got)
	}
	if got := f.mock.configuredEnv["API_TOKEN"]; got != "token-2" {
		t.Fatal("configured API_TOKEN does not carry the rotated value")
	}
	if _, ok := f.mock.configuredEnv["OLD_FLAG"]; ok || !slices.Equal(f.mock.configuredUnsetEnv, []string{"OLD_FLAG"}) {
		t.Fatalf("configure unset = %v, want OLD_FLAG removed", f.mock.configuredUnsetEnv)
	}
	if !f.mock.configuredReload {
		t.Fatal("configure did not mark the environment reload for new terminals")
	}
	if got := f.mock.configuredEnv["KANDEV_TASK_ID"]; got != "task-1" {
		t.Fatalf("managed KANDEV_TASK_ID = %q, want preserved", got)
	}
	if !slices.Equal(f.execution.RemovedEnvironmentKeys(), []string{"OLD_FLAG"}) {
		t.Fatalf("removed keys = %v, want OLD_FLAG for new local terminals", f.execution.RemovedEnvironmentKeys())
	}
	if actions := f.mock.getHTTPActions(); !slices.Equal(actions, []string{"agent-stop", "configure", "start"}) {
		t.Fatalf("helper requests = %v, want only the agent process restarted", actions)
	}
	if changes := f.pendingChanges(t); len(changes) != 0 {
		t.Fatalf("pending after reload = %v, want none", changes)
	}
	if record := f.storedRecord(t); record.ExecutionID != "exec-1" || record.EnvironmentID != "env-1" {
		t.Fatalf("record identity = %q %q, want the same execution and environment", record.ExecutionID, record.EnvironmentID)
	}
}

func TestReloadRestoresTheSameConversation(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.profile.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}}

	if err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1"); err != nil {
		t.Fatalf("ReloadAgentEnvironment: %v", err)
	}
	if !slices.Equal(f.mock.loadedSessionIDs, []string{"acp-conversation"}) {
		t.Fatalf("loaded sessions = %v, want the saved conversation", f.mock.loadedSessionIDs)
	}
	if slices.Contains(f.mock.getWSActions(), "agent.session.new") {
		t.Fatalf("reload issued session/new: %v", f.mock.getWSActions())
	}
	if f.execution.ACPSessionID() != "acp-conversation" || !f.execution.isSessionInitialized() {
		t.Fatalf("execution conversation = %q initialized=%v", f.execution.ACPSessionID(), f.execution.isSessionInitialized())
	}
	for _, event := range f.mgr.eventBus.(*MockEventBus).PublishedEvents {
		if event.Type == events.AgentContextReset {
			t.Fatal("reload published a context reset")
		}
	}
}

// An interrupted agent-started turn leaves the agent process stopped until the
// next prompt relaunches it. A reload starts that process itself.
func TestReloadOfRetiredAgentIsNotRelaunchedByTheNextPrompt(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.profile.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}}
	f.execution.agentStartedTurnRetired.Store(true)

	if err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1"); err != nil {
		t.Fatalf("ReloadAgentEnvironment: %v", err)
	}
	if err := f.mgr.EnsureAgentStartedTurnResumed(reloadContext(t), "session-1"); err != nil {
		t.Fatalf("EnsureAgentStartedTurnResumed: %v", err)
	}
	if actions := f.mock.getHTTPActions(); !slices.Equal(actions, []string{"agent-stop", "configure", "start"}) {
		t.Fatalf("helper requests = %v, want one agent start", actions)
	}
}

func TestReloadRestoreFailureKeepsResumeIdentity(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.profile.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}}
	before := f.records.records["session-1"]
	f.mock.mu.Lock()
	f.mock.sessionLoadError = "conversation not found"
	f.mock.mu.Unlock()

	err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1")
	if !errors.Is(err, ErrEnvironmentReloadRestoreFailed) {
		t.Fatalf("err = %v, want restore failed", err)
	}
	if slices.Contains(f.mock.getWSActions(), "agent.session.new") {
		t.Fatal("restore failure fell back to session/new")
	}
	if f.execution.ACPSessionID() != "acp-conversation" {
		t.Fatalf("ACP session = %q, want the saved conversation kept", f.execution.ACPSessionID())
	}
	if string(f.records.records["session-1"]) != string(before) {
		t.Fatal("restore failure replaced the launch record")
	}
}

func TestReloadConflictStopsNothing(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.mock.supportsUnsetEnv = false
	f.profile.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}}

	err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1")
	if !errors.Is(err, ErrAgentctlUpgradeRequired) {
		t.Fatalf("err = %v, want agentctl upgrade required", err)
	}
	if actions := f.mock.getHTTPActions(); slices.Contains(actions, "agent-stop") || slices.Contains(actions, "configure") {
		t.Fatalf("preflight failure touched the agent: %v", actions)
	}
	if env := f.execution.RuntimeEnvironment(); env["REGION"] != "eu" || env["OLD_FLAG"] != "1" {
		t.Fatalf("runtime environment changed on failure: %v", env)
	}
}

func TestReloadSecretFailureStopsNothingAndNamesTheKey(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.secrets.rotate("", "r2")

	err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1")
	if err == nil || !strings.Contains(err.Error(), "API_TOKEN") {
		t.Fatalf("err = %v, want a resolution error naming API_TOKEN", err)
	}
	if strings.Contains(err.Error(), "secret-1") {
		t.Fatal("resolution error exposes the secret ID")
	}
	if actions := f.mock.getHTTPActions(); slices.Contains(actions, "agent-stop") || slices.Contains(actions, "configure") {
		t.Fatalf("resolution failure touched the agent: %v", actions)
	}
}

func TestReloadKeepsRotationDuringReloadPending(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.secrets.rotate("token-2", "r2")
	f.secrets.onReveal = func(store *rotatingSecretStore) {
		store.onReveal = nil
		store.revision = "r3"
	}

	if err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1"); err != nil {
		t.Fatalf("ReloadAgentEnvironment: %v", err)
	}
	changes := f.pendingChanges(t)
	want := []runtimeenv.KeyChange{{Key: "API_TOKEN", Change: runtimeenv.KeyChanged, Cause: runtimeenv.CauseSecretValue}}
	if !slices.Equal(changes, want) {
		t.Fatalf("pending after a rotation during reload = %v, want %v", changes, want)
	}
}

func TestReloadRecordFailureIsReported(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	f.profile.EnvVars = []models.ProfileEnvVar{{Key: "REGION", Value: "us"}}
	f.records.currentExecutionIDs["session-1"] = "replacement-execution"

	err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1")
	if !errors.Is(err, ErrEnvironmentReloadRecordFailed) {
		t.Fatalf("err = %v, want record failed", err)
	}
}

func TestEnvironmentReloadEligibility(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	ctx := context.Background()
	if got := f.mgr.EnvironmentReloadEligibility(ctx, "session-1"); got != EnvironmentReloadAvailable {
		t.Fatalf("worktree session = %q, want available", got)
	}
	if got := f.mgr.EnvironmentReloadEligibility(ctx, "missing"); got != EnvironmentReloadNotRunning {
		t.Fatalf("missing session = %q, want not_running", got)
	}
	f.execution.ExecutorType = string(models.ExecutorTypeLocalDocker)
	if got := f.mgr.EnvironmentReloadEligibility(ctx, "session-1"); got != EnvironmentReloadUnsupportedExecutor {
		t.Fatalf("docker session = %q, want unsupported_executor", got)
	}
	f.execution.ExecutorType = string(models.ExecutorTypeLocal)
	f.execution.setACPSessionID("")
	if got := f.mgr.EnvironmentReloadEligibility(ctx, "session-1"); got != EnvironmentReloadCannotRestore {
		t.Fatalf("session without a saved conversation = %q, want cannot_restore", got)
	}
	f.execution.IsPassthrough = true
	if got := f.mgr.EnvironmentReloadEligibility(ctx, "session-1"); got != EnvironmentReloadPassthrough {
		t.Fatalf("passthrough session = %q, want passthrough", got)
	}
}

func TestEnvironmentReloadPendingFollowsTheLaunchRecord(t *testing.T) {
	f := newEnvironmentReloadFixture(t)
	ctx := context.Background()
	if pending, err := f.mgr.EnvironmentReloadPending(ctx, "session-1"); err != nil || pending {
		t.Fatalf("pending right after launch = %v, %v; want false", pending, err)
	}
	f.secrets.rotate("token-2", "r2")
	if pending, err := f.mgr.EnvironmentReloadPending(ctx, "session-1"); err != nil || !pending {
		t.Fatalf("pending after a rotation = %v, %v; want true", pending, err)
	}
	if err := f.mgr.ReloadAgentEnvironment(reloadContext(t), "session-1"); err != nil {
		t.Fatalf("ReloadAgentEnvironment: %v", err)
	}
	if pending, err := f.mgr.EnvironmentReloadPending(ctx, "session-1"); err != nil || pending {
		t.Fatalf("pending after reload = %v, %v; want false", pending, err)
	}
}
