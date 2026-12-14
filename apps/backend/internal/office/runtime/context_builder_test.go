package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
)

var errBoom = errors.New("boom")

func TestContextBuilderBuildsAndPersistsRuntimeSnapshot(t *testing.T) {
	agents := &recordingAgentReader{
		agent: &models.AgentInstance{
			ID:          "agent-1",
			WorkspaceID: "ws-1",
			Role:        models.AgentRoleCEO,
		},
	}
	store := &recordingRunSnapshotStore{}
	builder := ContextBuilder{Agents: agents, Runs: store}
	run := &runsmodels.Run{
		ID:             "run-1",
		AgentProfileID: "agent-1",
		Reason:         "task_assigned",
		Payload:        `{"task_id":"task-1","session_id":"session-1"}`,
	}

	runCtx, err := builder.BuildAndPersist(context.Background(), run)
	if err != nil {
		t.Fatalf("BuildAndPersist: %v", err)
	}

	if runCtx.WorkspaceID != "ws-1" || runCtx.AgentID != "agent-1" {
		t.Fatalf("unexpected identity: %+v", runCtx)
	}
	if runCtx.TaskID != "task-1" || runCtx.SessionID != "session-1" {
		t.Fatalf("unexpected task/session: %+v", runCtx)
	}
	if !runCtx.Capabilities.Allows(CapabilityCreateAgent) {
		t.Fatal("expected CEO runtime context to allow create_agent")
	}
	if len(store.calls) != 1 {
		t.Fatalf("expected 1 snapshot write, got %d", len(store.calls))
	}
	var caps Capabilities
	if err := json.Unmarshal([]byte(store.calls[0].Capabilities), &caps); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if !caps.Allows(CapabilityCreateAgent) {
		t.Fatal("persisted capabilities should include create_agent")
	}
}

type selectedChatProject struct{}

func (selectedChatProject) AgentChatRunProject(context.Context, string, string, string, string) (string, error) {
	return "project", nil
}
func (selectedChatProject) AgentChatProjectRunnerTasks(context.Context, string, string, string, int) ([]string, error) {
	return []string{"assigned"}, nil
}
func (selectedChatProject) AgentChatProjectCanRunTask(_ context.Context, _, projectID, agentID, taskID string) (bool, error) {
	return projectID == "project" && agentID == "employee" && taskID == "assigned", nil
}

func TestProjectChatUsesEmployeePermissionsForDelegation(t *testing.T) {
	for _, allow := range []bool{false, true} {
		opts := `{"can_assign_tasks":false}`
		if allow {
			opts = `{"can_assign_tasks":true}`
		}
		agent := &models.AgentInstance{ID: "employee", WorkspaceID: "ws", Role: models.AgentRoleWorker, Permissions: opts}
		builder := ContextBuilder{Agents: &recordingAgentReader{agent: agent}, Runs: &recordingRunSnapshotStore{}, ChatProjects: selectedChatProject{}}
		run := &runsmodels.Run{ID: "r", AgentProfileID: agent.ID, Reason: "task_comment", Payload: `{"task_id":"chat"}`}
		current, err := builder.BuildAndPersist(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		var caps Capabilities
		if err := json.Unmarshal([]byte(run.Capabilities), &caps); err != nil {
			t.Fatal(err)
		}
		if caps.ChatProjectID != "project" || caps.CanSpawnAgentRun != allow || !current.CanMutateTask("assigned") || current.CanMutateTask("other-card") || current.CanMutateTask("chat") {
			t.Fatalf("unexpected chat permissions: %+v", caps)
		}
		runs := &recordingRunSpawner{}
		actions := NewActions(ActionDependencies{
			Runs:          runs,
			AgentModifier: &recordingAgentModifier{agents: map[string]*models.AgentInstance{"recipient": {ID: "recipient", WorkspaceID: "ws"}}},
			ChatProjects:  selectedChatProject{},
		})
		err = actions.SpawnAgentRun(t.Context(), current, SpawnAgentRunInput{AgentID: "recipient", Reason: "heartbeat"})
		if !allow {
			if !errors.Is(err, ErrCapabilityDenied) || len(runs.calls) != 0 {
				t.Fatalf("unauthorized delegation: %v", err)
			}
		} else if err != nil || len(runs.calls) != 1 || runs.calls[0].AgentID != "recipient" {
			t.Fatalf("authorized delegation failed: %v", err)
		}
		if !allow {
			continue
		}
		err = actions.SpawnAgentRun(t.Context(), current, SpawnAgentRunInput{
			AgentID: "recipient", Reason: "heartbeat", Payload: map[string]interface{}{"task_id": "assigned"},
		})
		if err != nil || len(runs.calls) != 2 {
			t.Fatalf("eligible task delegation failed: calls=%d err=%v", len(runs.calls), err)
		}
		err = actions.SpawnAgentRun(t.Context(), current, SpawnAgentRunInput{
			AgentID: "recipient", Reason: "heartbeat", Payload: map[string]interface{}{"task_id": "other-card"},
		})
		if !errors.Is(err, ErrTaskOutOfScope) || len(runs.calls) != 2 {
			t.Fatalf("out-of-scope task delegation: calls=%d err=%v", len(runs.calls), err)
		}
	}
}

type recordingAgentReader struct {
	agent *models.AgentInstance
}

func (r *recordingAgentReader) GetAgentInstance(_ context.Context, _ string) (*models.AgentInstance, error) {
	return r.agent, nil
}

func (r *recordingAgentReader) ListAgentInstances(_ context.Context, _ string) ([]*models.AgentInstance, error) {
	return []*models.AgentInstance{r.agent}, nil
}

func (r *recordingAgentReader) ListAgentInstancesByIDs(
	_ context.Context,
	_ []string,
) ([]*models.AgentInstance, error) {
	return []*models.AgentInstance{r.agent}, nil
}

type recordingRunSnapshotStore struct {
	calls    []snapshotCall
	casCalls []snapshotCall
	runs     map[string]*runsmodels.Run
	casWins  bool
	casErr   error
	getErr   error
}

type snapshotCall struct {
	RunID         string
	Capabilities  string
	InputSnapshot string
	SessionID     string
	// PrevCapabilities is recorded only on a CAS call — it is the value the
	// compare-and-swap guarantee rests on, so an assertion on it can tell a
	// correctly-fed CAS from one seeded with the wrong prior value.
	PrevCapabilities string
}

func (s *recordingRunSnapshotStore) UpdateRunRuntimeSnapshot(
	_ context.Context,
	id string,
	capabilities string,
	inputSnapshot string,
	sessionID string,
) error {
	s.calls = append(s.calls, snapshotCall{
		RunID:         id,
		Capabilities:  capabilities,
		InputSnapshot: inputSnapshot,
		SessionID:     sessionID,
	})
	return nil
}

type stubSeatResolver struct {
	held    bool
	err     error
	taskID  string
	agentID string
}

func (r *stubSeatResolver) HoldsDecisionSeat(_ context.Context, taskID, agentID string) (bool, error) {
	r.taskID = taskID
	r.agentID = agentID
	return r.held, r.err
}

func buildTestRunContext(t *testing.T, seats DecisionSeatResolver) RunContext {
	t.Helper()
	agents := &recordingAgentReader{
		agent: &models.AgentInstance{ID: "agent-1", WorkspaceID: "ws-1", Role: models.AgentRoleWorker},
	}
	builder := ContextBuilder{Agents: agents, Runs: &recordingRunSnapshotStore{}, Seats: seats}
	run := &runsmodels.Run{
		ID:             "run-1",
		AgentProfileID: "agent-1",
		Reason:         "task_assigned",
		Payload:        `{"task_id":"task-1"}`,
	}
	runCtx, err := builder.Build(context.Background(), run)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return runCtx
}

func hasAvailableAction(runCtx RunContext, want string) bool {
	for _, action := range runCtx.AvailableActions {
		if action == want {
			return true
		}
	}
	return false
}

func TestContextBuilderGrantsRecordStepDecisionForSeatHolder(t *testing.T) {
	runCtx := buildTestRunContext(t, &stubSeatResolver{held: true})
	if !hasAvailableAction(runCtx, AvailableActionRecordStepDecision) {
		t.Fatal("expected seat holder to be granted record_step_decision")
	}
}

func TestContextBuilderDeniesRecordStepDecisionForNonHolder(t *testing.T) {
	runCtx := buildTestRunContext(t, &stubSeatResolver{held: false})
	if hasAvailableAction(runCtx, AvailableActionRecordStepDecision) {
		t.Fatal("expected non-holder to be denied record_step_decision")
	}
}

func TestContextBuilderDeniesRecordStepDecisionWhenResolverNil(t *testing.T) {
	runCtx := buildTestRunContext(t, nil)
	if hasAvailableAction(runCtx, AvailableActionRecordStepDecision) {
		t.Fatal("expected nil resolver to deny record_step_decision")
	}
}

func TestContextBuilderReturnsResolverError(t *testing.T) {
	seats := &stubSeatResolver{held: true, err: errBoom}
	builder := ContextBuilder{
		Agents: &recordingAgentReader{
			agent: &models.AgentInstance{ID: "agent-1", WorkspaceID: "ws-1", Role: models.AgentRoleWorker},
		},
		Seats: seats,
	}
	run := &runsmodels.Run{ID: "run-1", AgentProfileID: "agent-1", Payload: `{"task_id":"task-1"}`}
	if _, err := builder.Build(context.Background(), run); !errors.Is(err, errBoom) {
		t.Fatalf("expected resolver error to abort context build, got %v", err)
	}
}

func TestContextBuilderDeniesRecordStepDecisionForTasklessRun(t *testing.T) {
	agents := &recordingAgentReader{
		agent: &models.AgentInstance{ID: "agent-1", WorkspaceID: "ws-1", Role: models.AgentRoleWorker},
	}
	builder := ContextBuilder{
		Agents: agents,
		Runs:   &recordingRunSnapshotStore{},
		Seats:  &stubSeatResolver{held: true},
	}
	run := &runsmodels.Run{ID: "run-1", AgentProfileID: "agent-1", Reason: "heartbeat", Payload: "{}"}
	runCtx, err := builder.Build(context.Background(), run)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if hasAvailableAction(runCtx, AvailableActionRecordStepDecision) {
		t.Fatal("expected taskless run to deny record_step_decision")
	}
}

func TestContextBuilderPersistsSeatActionAsAdvisoryMetadata(t *testing.T) {
	store := &recordingRunSnapshotStore{}
	seats := &stubSeatResolver{held: true}
	builder := ContextBuilder{
		Agents: &recordingAgentReader{
			agent: &models.AgentInstance{
				ID:          "agent-1",
				WorkspaceID: "ws-1",
				Role:        models.AgentRoleWorker,
			},
		},
		Runs:  store,
		Seats: seats,
	}
	run := &runsmodels.Run{
		ID:             "run-1",
		AgentProfileID: "agent-1",
		Reason:         "task_review_requested",
		Payload:        `{"task_id":"task-1"}`,
	}

	runCtx, err := builder.BuildAndPersist(context.Background(), run)
	if err != nil {
		t.Fatalf("BuildAndPersist: %v", err)
	}
	if seats.taskID != "task-1" || seats.agentID != "agent-1" {
		t.Fatalf("seat resolver received task=%q agent=%q", seats.taskID, seats.agentID)
	}

	rawContext, err := json.Marshal(runCtx)
	if err != nil {
		t.Fatalf("marshal run context: %v", err)
	}
	var contextSnapshot map[string]any
	if err := json.Unmarshal(rawContext, &contextSnapshot); err != nil {
		t.Fatalf("decode run context: %v", err)
	}
	actions, ok := contextSnapshot["available_actions"].([]any)
	if !ok || len(actions) != 1 || actions[0] != "record_step_decision" {
		t.Fatalf("expected advisory record_step_decision action, got %#v", contextSnapshot["available_actions"])
	}

	var capabilities map[string]any
	if err := json.Unmarshal([]byte(store.calls[0].Capabilities), &capabilities); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if _, ok := capabilities["record_step_decision"]; ok {
		t.Fatalf("record_step_decision must not be serialized as a runtime capability: %s", store.calls[0].Capabilities)
	}
}

// TestContextBuilderLostCASRaceAdoptsWinnerSnapshotVerbatim proves a build
// that loses the scope CAS race adopts the winner's exact persisted
// input_snapshot instead of re-marshaling its own RunContext with only the
// task scope patched in. Before this fix, the loser's own (possibly
// different, e.g. after a concurrent agent permission change) capabilities
// and session id would silently overwrite the winner's already-persisted
// values via a second, unguarded write.
func TestContextBuilderLostCASRaceAdoptsWinnerSnapshotVerbatim(t *testing.T) {
	winnerCtx := RunContext{
		WorkspaceID: "ws-1",
		AgentID:     "agent-1",
		RunID:       "run-1",
		SessionID:   "winner-session",
		Capabilities: Capabilities{
			CanCreateTasks:  true,
			AllowedTaskIDs:  []string{"task-9"},
			TaskScopeSource: TaskScopeSourceRunnerSet,
		},
	}
	winnerCaps, err := MarshalCapabilities(winnerCtx.Capabilities)
	if err != nil {
		t.Fatalf("marshal winner capabilities: %v", err)
	}
	winnerInput, err := MarshalRunContext(winnerCtx)
	if err != nil {
		t.Fatalf("marshal winner run context: %v", err)
	}

	store := &recordingRunSnapshotStore{
		casWins: false,
		runs: map[string]*runsmodels.Run{
			"run-1": {
				ID:            "run-1",
				Capabilities:  winnerCaps,
				InputSnapshot: winnerInput,
				SessionID:     winnerCtx.SessionID,
			},
		},
	}
	builder := ContextBuilder{
		Agents: &recordingAgentReader{
			// This build's own agent read disagrees with the winner's
			// snapshot (CanCreateTasks=false here vs. true above), modeling
			// a concurrent permission change between the two builds.
			agent: &models.AgentInstance{ID: "agent-1", WorkspaceID: "ws-1", Role: models.AgentRoleWorker},
		},
		Runs: store,
	}
	run := &runsmodels.Run{ID: "run-1", AgentProfileID: "agent-1", Reason: "heartbeat", Payload: "{}"}

	runCtx, err := builder.BuildAndPersist(context.Background(), run)
	if err != nil {
		t.Fatalf("BuildAndPersist: %v", err)
	}

	if runCtx.SessionID != winnerCtx.SessionID {
		t.Fatalf("session id = %q, want winner's %q", runCtx.SessionID, winnerCtx.SessionID)
	}
	if !runCtx.Capabilities.CanCreateTasks {
		t.Fatal("expected winner's CanCreateTasks=true to survive, not this build's own false")
	}
	if len(runCtx.Capabilities.AllowedTaskIDs) != 1 || runCtx.Capabilities.AllowedTaskIDs[0] != "task-9" {
		t.Fatalf("unexpected allowed task ids: %v", runCtx.Capabilities.AllowedTaskIDs)
	}
	if len(store.calls) != 0 {
		t.Fatalf("expected no additional snapshot write after adopting winner's snapshot, got %d", len(store.calls))
	}
	if run.Capabilities != winnerCaps || run.InputSnapshot != winnerInput || run.SessionID != winnerCtx.SessionID {
		t.Fatal("expected run's in-memory fields to mirror the winner's persisted snapshot")
	}
}

func (s *recordingRunSnapshotStore) UpdateRunRuntimeSnapshotCAS(
	_ context.Context,
	id string,
	prevCapabilities string,
	capabilities string,
	inputSnapshot string,
	sessionID string,
) (bool, error) {
	s.casCalls = append(s.casCalls, snapshotCall{
		RunID:            id,
		Capabilities:     capabilities,
		InputSnapshot:    inputSnapshot,
		SessionID:        sessionID,
		PrevCapabilities: prevCapabilities,
	})
	if s.casErr != nil {
		return false, s.casErr
	}
	win := s.casWins
	if win {
		s.calls = append(s.calls, s.casCalls[len(s.casCalls)-1])
	}
	return win, nil
}

func (s *recordingRunSnapshotStore) GetRunByID(_ context.Context, id string) (*runsmodels.Run, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if run, ok := s.runs[id]; ok {
		return run, nil
	}
	return &runsmodels.Run{ID: id}, nil
}
