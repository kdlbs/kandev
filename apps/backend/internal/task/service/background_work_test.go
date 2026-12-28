package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

func TestBackgroundWorkOutputMergeUsesJSONDeliveredUTF8Offsets(t *testing.T) {
	first := streams.WorkloadOutputChunk{
		Chunk:  string([]byte{0xff, 'A'}),
		Offset: 0,
	}
	first = jsonRoundTripWorkloadOutput(t, first)
	output, offset, duplicate, gap := mergeChunkIntoOutput("", 0, first.Chunk, first.Offset)
	require.False(t, duplicate)
	require.False(t, gap)
	require.Equal(t, "\uFFFDA", output)
	require.Equal(t, int64(len(output)), offset)

	second := jsonRoundTripWorkloadOutput(t, streams.WorkloadOutputChunk{
		Chunk:  "B",
		Offset: offset,
	})
	output, offset, duplicate, gap = mergeChunkIntoOutput(output, offset, second.Chunk, second.Offset)
	require.False(t, duplicate)
	require.False(t, gap)
	require.Equal(t, "\uFFFDAB", output)
	require.Equal(t, int64(len(output)), offset)
}

func jsonRoundTripWorkloadOutput(t *testing.T, chunk streams.WorkloadOutputChunk) streams.WorkloadOutputChunk {
	t.Helper()
	encoded, err := json.Marshal(chunk)
	if err != nil {
		t.Fatal(err)
	}
	var delivered streams.WorkloadOutputChunk
	if err := json.Unmarshal(encoded, &delivered); err != nil {
		t.Fatal(err)
	}
	return delivered
}

func TestBackgroundWorkOutputBounds(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	workID := uuid.New().String()

	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	now := time.Now().UTC()
	obs := streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    workID,
		Kind:      streams.WorkloadKindShell,
		Title:     "large output test",
		State:     streams.RunStateRunning,
		StartedAt: &now,
	}
	if err := svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID); err != nil {
		t.Fatalf("RecordBackgroundWorkloadObservation: %v", err)
	}

	// Append large output chunks exceeding 200KB limit
	chunk1 := strings.Repeat("a", 150*1024)
	chunk2 := strings.Repeat("b", 100*1024)

	err := svc.AppendBackgroundWorkloadOutput(ctx, streams.WorkloadOutputChunk{
		WorkID: workID,
		Chunk:  chunk1,
		Offset: 0,
	}, sessionID)
	if err != nil {
		t.Fatalf("AppendBackgroundWorkloadOutput chunk 1: %v", err)
	}

	err = svc.AppendBackgroundWorkloadOutput(ctx, streams.WorkloadOutputChunk{
		WorkID: workID,
		Chunk:  chunk2,
		Offset: int64(len(chunk1)),
	}, sessionID)
	if err != nil {
		t.Fatalf("AppendBackgroundWorkloadOutput chunk 2: %v", err)
	}

	got, err := svc.GetBackgroundWorkload(ctx, sessionID, workID)
	if err != nil {
		t.Fatalf("GetBackgroundWorkload: %v", err)
	}
	if got == nil {
		t.Fatalf("expected workload, got nil")
	}

	const maxOutputLength = 200 * 1024
	if len(got.Output) != maxOutputLength {
		t.Fatalf("output length = %d, want %d", len(got.Output), maxOutputLength)
	}
	if !got.OutputTruncated {
		t.Fatalf("expected OutputTruncated = true")
	}
	if !strings.HasSuffix(got.Output, chunk2) {
		t.Fatalf("expected output to end with chunk2")
	}
}

func TestBackgroundWorkOutputMarksMissingOffsetAsTruncated(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const sessionID, taskID, workID = "gap-session", "gap-task", "gap-work"

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "gap-ws", Name: "Gap WS"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "gap-ws", Title: "Gap"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}))
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
		WorkID: workID, Kind: streams.WorkloadKindSubagent, State: streams.RunStateRunning,
	}, taskID, sessionID))

	require.NoError(t, svc.AppendBackgroundWorkloadOutput(ctx, streams.WorkloadOutputChunk{
		WorkID: workID, Chunk: "later", Offset: 5,
	}, sessionID))
	got, err := svc.GetBackgroundWorkload(ctx, sessionID, workID)
	require.NoError(t, err)
	require.Equal(t, "later", got.Output)
	require.Equal(t, int64(10), got.OutputOffset)
	require.True(t, got.OutputTruncated, "a forward offset gap means earlier output was lost")
}

func TestMarkBackgroundWorkloadOutputTruncated(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const sessionID, taskID, workID = "marker-session", "marker-task", "marker-work"

	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "marker-ws", Name: "Marker WS"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "marker-ws", Title: "Marker"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}))
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
		WorkID: workID, Kind: streams.WorkloadKindSubagent, State: streams.RunStateRunning,
	}, taskID, sessionID))

	require.NoError(t, svc.MarkBackgroundWorkloadOutputTruncated(ctx, sessionID, workID))
	got, err := svc.GetBackgroundWorkload(ctx, sessionID, workID)
	require.NoError(t, err)
	require.True(t, got.OutputTruncated)
}

func TestBackgroundWorkServiceObservations(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	workID := uuid.New().String()

	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	now := time.Now().UTC()
	obs := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       workID,
		Kind:         streams.WorkloadKindSubagent,
		Title:        "code reviewer",
		State:        streams.RunStateRunning,
		OriginTurnID: "turn-1",
		SourceCallID: "call-1",
		StartedAt:    &now,
		Revision:     1,
	}

	if err := svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID); err != nil {
		t.Fatalf("RecordBackgroundWorkloadObservation: %v", err)
	}

	list, err := svc.ListBackgroundWorkloads(ctx, sessionID)
	if err != nil {
		t.Fatalf("ListBackgroundWorkloads: %v", err)
	}
	if len(list) != 1 || list[0].ID != workID {
		t.Fatalf("unexpected workloads list: %#v", list)
	}

	// Monotonic state transition
	finished := now.Add(5 * time.Second)
	exitCode := 0
	obs.State = streams.RunStateCompleted
	obs.FinishedAt = &finished
	obs.ExitCode = &exitCode
	obs.Revision = 2

	if err := svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID); err != nil {
		t.Fatalf("RecordBackgroundWorkloadObservation terminal: %v", err)
	}

	got, err := svc.GetBackgroundWorkload(ctx, sessionID, workID)
	if err != nil {
		t.Fatalf("GetBackgroundWorkload: %v", err)
	}
	if got.State != "completed" || got.ExitCode == nil || *got.ExitCode != 0 {
		t.Fatalf("unexpected workload state: %#v", got)
	}
}

func TestBackgroundWorkReadAuthorization(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	workID := uuid.New().String()

	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "A Workspace", OwnerID: "user-a"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	now := time.Now().UTC()
	obs := streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    workID,
		Kind:      streams.WorkloadKindShell,
		Title:     "private work",
		State:     streams.RunStateRunning,
		StartedAt: &now,
	}
	if err := svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, sessionID); err != nil {
		t.Fatalf("RecordBackgroundWorkloadObservation: %v", err)
	}

	// Internal or owner access succeeds
	ownerCtx := ctxAs("user-a")
	list, err := svc.ListBackgroundWorkloads(ownerCtx, sessionID)
	if err != nil || len(list) != 1 {
		t.Fatalf("owner ListBackgroundWorkloads: got %v, err %v", list, err)
	}
	got, err := svc.GetBackgroundWorkload(ownerCtx, sessionID, workID)
	if err != nil || got == nil {
		t.Fatalf("owner GetBackgroundWorkload: got %v, err %v", got, err)
	}

	// Unauthorized user access is denied
	otherCtx := ctxAs("user-b")
	_, err = svc.ListBackgroundWorkloads(otherCtx, sessionID)
	if err == nil {
		t.Fatalf("expected unauthorized user to fail ListBackgroundWorkloads")
	}
	_, err = svc.GetBackgroundWorkload(otherCtx, sessionID, workID)
	if err == nil {
		t.Fatalf("expected unauthorized user to fail GetBackgroundWorkload")
	}
}

func TestSettleOpenBackgroundWorkloadsEndsOnlyNonTerminalRows(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	otherSessionID := uuid.New().String()
	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: otherSessionID, TaskID: taskID})

	record := func(session, workID string, state streams.RunState) {
		t.Helper()
		obs := streams.WorkloadRunObservation{WorkID: workID, Kind: streams.WorkloadKindShell, State: state}
		if err := svc.RecordBackgroundWorkloadObservation(ctx, obs, taskID, session); err != nil {
			t.Fatalf("RecordBackgroundWorkloadObservation(%s): %v", workID, err)
		}
	}
	record(sessionID, "running-shell", streams.RunStateRunning)
	record(sessionID, "waiting-monitor", streams.RunStateWaiting)
	record(sessionID, "unknown-subagent", streams.RunStateUnknown)
	record(sessionID, "done-shell", streams.RunStateCompleted)
	record(otherSessionID, "other-running", streams.RunStateRunning)

	settled, err := svc.SettleOpenBackgroundWorkloads(ctx, sessionID)
	if err != nil {
		t.Fatalf("SettleOpenBackgroundWorkloads: %v", err)
	}
	if len(settled) != 3 {
		t.Fatalf("settled %d workloads, want 3: %#v", len(settled), settled)
	}
	for _, obs := range settled {
		if obs.State != streams.RunStateEnded || obs.FinishedAt == nil || obs.SessionID != sessionID {
			t.Fatalf("settled observation not ended for session: %#v", obs)
		}
	}

	for _, workID := range []string{"running-shell", "waiting-monitor", "unknown-subagent"} {
		got, err := svc.GetBackgroundWorkload(ctx, sessionID, workID)
		if err != nil || got == nil {
			t.Fatalf("GetBackgroundWorkload(%s): %v %#v", workID, err, got)
		}
		if got.State != string(streams.RunStateEnded) || got.FinishedAt == nil || got.Revision < 2 {
			t.Fatalf("%s not settled: state=%s finished=%v revision=%d", workID, got.State, got.FinishedAt, got.Revision)
		}
	}
	done, _ := svc.GetBackgroundWorkload(ctx, sessionID, "done-shell")
	if done.State != string(streams.RunStateCompleted) {
		t.Fatalf("terminal row changed: %s", done.State)
	}
	other, _ := svc.GetBackgroundWorkload(ctx, otherSessionID, "other-running")
	if other.State != string(streams.RunStateRunning) {
		t.Fatalf("other session's row changed: %s", other.State)
	}

	again, err := svc.SettleOpenBackgroundWorkloads(ctx, sessionID)
	if err != nil || len(again) != 0 {
		t.Fatalf("second settle = %d rows, err %v; want 0", len(again), err)
	}
}

func TestSettledWorkloadIgnoresLateRunningReplay(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	running := streams.WorkloadRunObservation{
		WorkID: "shell", Kind: streams.WorkloadKindShell, State: streams.RunStateRunning,
		Command: "npm run build --watch",
	}
	if err := svc.RecordBackgroundWorkloadObservation(ctx, running, taskID, sessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SettleOpenBackgroundWorkloads(ctx, sessionID); err != nil {
		t.Fatal(err)
	}
	update := running
	update.Command = ""
	if err := svc.RecordBackgroundWorkloadObservation(ctx, update, taskID, sessionID); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.GetBackgroundWorkload(ctx, sessionID, "shell")
	if got.State != string(streams.RunStateEnded) {
		t.Fatalf("late running replay reopened a settled workload: %s", got.State)
	}
	if got.Command != running.Command {
		t.Fatalf("late update lost exact command: %q, want %q", got.Command, running.Command)
	}
}

func TestSettleOpenBackgroundWorkloadsEndsOpenRunsAndListsOpenSessions(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	running := streams.WorkloadRunObservation{
		WorkID: "shell", RunID: "run-1", Kind: streams.WorkloadKindShell, State: streams.RunStateRunning,
	}
	if err := svc.RecordBackgroundWorkloadObservation(ctx, running, taskID, sessionID); err != nil {
		t.Fatal(err)
	}
	open, err := svc.ListSessionIDsWithOpenBackgroundWork(ctx)
	if err != nil || len(open) != 1 || open[0] != sessionID {
		t.Fatalf("open sessions = %v, %v; want [%s]", open, err, sessionID)
	}

	if _, err := svc.SettleOpenBackgroundWorkloads(ctx, sessionID); err != nil {
		t.Fatal(err)
	}
	runs, err := repo.ListBackgroundRunsByWorkload(ctx, sessionID, "shell")
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v, %v", runs, err)
	}
	if runs[0].State != string(streams.RunStateEnded) || runs[0].FinishedAt == nil {
		t.Fatalf("run not ended: %#v", runs[0])
	}
	open, err = svc.ListSessionIDsWithOpenBackgroundWork(ctx)
	if err != nil || len(open) != 0 {
		t.Fatalf("open sessions after settle = %v, %v", open, err)
	}
}

func TestSettledWorkloadAcceptsLateTerminalOutcome(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	running := streams.WorkloadRunObservation{WorkID: "shell", Kind: streams.WorkloadKindShell, State: streams.RunStateRunning}
	if err := svc.RecordBackgroundWorkloadObservation(ctx, running, taskID, sessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SettleOpenBackgroundWorkloads(ctx, sessionID); err != nil {
		t.Fatal(err)
	}
	exitCode := 0
	completed := streams.WorkloadRunObservation{
		WorkID: "shell", Kind: streams.WorkloadKindShell, State: streams.RunStateCompleted, ExitCode: &exitCode,
	}
	if err := svc.RecordBackgroundWorkloadObservation(ctx, completed, taskID, sessionID); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.GetBackgroundWorkload(ctx, sessionID, "shell")
	if got.State != string(streams.RunStateCompleted) || got.ExitCode == nil || *got.ExitCode != 0 {
		t.Fatalf("late completion did not replace the settled state: %#v", got)
	}
}

func TestTerminalReplayPreservesSettledFinishedAtAndTitle(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()
	_ = repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"})
	_ = repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"})
	_ = repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID})

	started := time.Now().UTC()
	finished := started.Add(time.Minute)
	running := streams.WorkloadRunObservation{
		WorkID: "subagent", Kind: streams.WorkloadKindSubagent, Title: "Task",
		State: streams.RunStateRunning, StartedAt: &started, Revision: 1,
	}
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, running, taskID, sessionID))

	completed := running
	completed.State = streams.RunStateCompleted
	completed.FinishedAt = &finished
	completed.Revision = 2
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, completed, taskID, sessionID))

	replayedAt := finished.Add(time.Minute)
	replay := completed
	replay.Title = ""
	replay.FinishedAt = &replayedAt
	replay.Revision = 3
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, replay, taskID, sessionID))

	got, err := svc.GetBackgroundWorkload(ctx, sessionID, "subagent")
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, string(streams.RunStateCompleted), got.State)
	require.NotNil(t, got.FinishedAt)
	require.True(t, got.FinishedAt.Equal(finished), "terminal replay moved finished_at")
	require.Equal(t, "Task", got.Title, "terminal replay erased the launch title")
	require.Equal(t, int64(3), got.Revision)
}

func TestCodexReplayExit(t *testing.T) {
	t.Run("partial failure", testReplayPartialFailure)
	t.Run("concurrent update", testReplayConcurrentUpdate)
	svc, ctx, task, session, repo := newBackgroundWorkSession(t)
	const id = `"native":shell:exec-1`
	launch := streams.WorkloadRunObservation{WorkID: id, Kind: streams.WorkloadKindShell, State: streams.RunStateRunning,
		Output: "partial", Command: "build", OriginTurnID: "original", SourceCallID: "launch"}
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, launch, task, session))
	launch.WorkID = `"native":shell:successor`
	launch.RunID = "newer"
	require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, launch, task, session))
	code := -1
	exit := streams.ReplayShellExit{State: streams.RunStateFailed, ExitCode: &code}
	exits := map[string]streams.ReplayShellExit{id: exit, launch.WorkID: exit, `"native":shell:foreground`: exit}
	apply := func(root string) []streams.WorkloadRunObservation {
		changes, err := svc.ReconcileReplayShellExits(ctx, task, session, root, exits)
		require.NoError(t, err)
		return changes
	}
	require.Empty(t, apply("other"))
	require.Len(t, apply("native"), 1)
	code = 0
	exits[id] = streams.ReplayShellExit{State: streams.RunStateCompleted, ExitCode: &code}
	require.Empty(t, apply("native"))
	saved, err := repo.GetBackgroundWorkload(ctx, session, id)
	require.NoError(t, err)
	require.Equal(t, "failed", saved.State)
	require.Equal(t, -1, *saved.ExitCode)
	require.Equal(t, "partial", saved.Output)
	require.Equal(t, "original", saved.OriginTurnID)
	require.Equal(t, "build", saved.Command)
	other, err := repo.GetBackgroundWorkload(ctx, session, launch.WorkID)
	require.NoError(t, err)
	require.Equal(t, "running", other.State)
	rows, err := svc.backgroundWork.ListBackgroundWorkloadsBySession(ctx, session)
	require.NoError(t, err)
	require.Len(t, rows, 2)
}

type replayWriteFailures struct {
	repository.BackgroundWorkRepository
	transient bool
}

func (r *replayWriteFailures) CompareAndSwapBackgroundWorkloadAndRun(
	ctx context.Context, job *models.BackgroundWorkload, run *models.BackgroundRun, revision *int64,
) (*models.BackgroundWorkload, *models.BackgroundRun, error) {
	switch job.ID {
	case `"native":shell:broken`:
		return nil, nil, errors.New("persistent failure")
	case `"native":shell:retry`:
		if !r.transient {
			r.transient = true
			return nil, nil, errors.New("temporary failure")
		}
	}
	return r.BackgroundWorkRepository.CompareAndSwapBackgroundWorkloadAndRun(ctx, job, run, revision)
}

func testReplayPartialFailure(t *testing.T) {
	svc, ctx, task, session, _ := newBackgroundWorkSession(t)
	exits := map[string]streams.ReplayShellExit{}
	for _, id := range []string{`"native":shell:broken`, `"native":shell:retry`, `"native":shell:healthy`} {
		require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, streams.WorkloadRunObservation{
			WorkID: id, Kind: streams.WorkloadKindShell, State: streams.RunStateRunning,
		}, task, session))
		exits[id] = streams.ReplayShellExit{State: streams.RunStateInterrupted}
	}
	svc.backgroundWork = &replayWriteFailures{BackgroundWorkRepository: svc.backgroundWork}
	changes, err := svc.ReconcileReplayShellExits(ctx, task, session, "native", exits)
	require.ErrorContains(t, err, "persistent failure")
	require.Len(t, changes, 2)
	require.ElementsMatch(t, []string{`"native":shell:retry`, `"native":shell:healthy`}, []string{changes[0].WorkID, changes[1].WorkID})
}

func testReplayConcurrentUpdate(t *testing.T) {
	for _, successor := range []bool{false, true} {
		svc, ctx, task, session, repo := newBackgroundWorkSession(t)
		const id = `"native":shell:busy`
		launch := streams.WorkloadRunObservation{WorkID: id, Kind: streams.WorkloadKindShell, State: streams.RunStateRunning}
		require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, launch, task, session))
		stale, err := repo.GetBackgroundWorkload(ctx, session, id)
		require.NoError(t, err)
		appendOutput := func() {
			require.NoError(t, svc.AppendBackgroundWorkloadOutput(ctx, streams.WorkloadOutputChunk{WorkID: id, Chunk: "more"}, session))
		}
		if successor {
			launch.RunID = "replacement"
			require.NoError(t, svc.RecordBackgroundWorkloadObservation(ctx, launch, task, session))
		} else {
			appendOutput()
		}
		changed, err := svc.applyReplayShellExit(ctx, stale, streams.ReplayShellExit{State: streams.RunStateInterrupted})
		require.NoError(t, err)
		appendOutput()
		saved, err := repo.GetBackgroundWorkload(ctx, session, id)
		require.NoError(t, err)
		if successor {
			require.Nil(t, changed)
			require.Equal(t, "replacement", saved.RunID)
			require.Equal(t, "running", saved.State)
		} else {
			require.NotNil(t, changed)
			require.Equal(t, "moremore", saved.Output)
			require.Equal(t, "interrupted", saved.State)
		}
	}
}
