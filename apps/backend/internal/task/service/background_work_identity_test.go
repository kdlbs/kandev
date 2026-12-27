package service

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func newBackgroundWorkSession(t *testing.T) (*Service, context.Context, string, string, backgroundRunLister) {
	t.Helper()
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	wsID := uuid.New().String()
	taskID := uuid.New().String()
	sessionID := uuid.New().String()

	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Test WS"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Task"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	return svc, ctx, taskID, sessionID, repo
}

type backgroundRunLister interface {
	ListBackgroundRunsByWorkload(ctx context.Context, sessionID, workloadID string) ([]*models.BackgroundRun, error)
	GetBackgroundRun(ctx context.Context, sessionID, id string) (*models.BackgroundRun, error)
	GetBackgroundWorkload(ctx context.Context, sessionID, id string) (*models.BackgroundWorkload, error)
}

// TestRecordBackgroundWorkPreservesLaunchIdentity pins AC-007.1/.5: the
// settlement update has no turn context, but it must not erase the launch
// call, source message, parent, or origin turn recorded at launch time.
func TestRecordBackgroundWorkPreservesLaunchIdentity(t *testing.T) {
	svc, ctx, taskID, sessionID, _ := newBackgroundWorkSession(t)
	parentID := "parent-work"
	launch := streams.WorkloadRunObservation{
		SessionID:       sessionID,
		WorkID:          "shell-1",
		RunID:           "shell-1",
		Kind:            streams.WorkloadKindShell,
		Title:           "CI poller",
		State:           streams.RunStateRunning,
		SourceCallID:    "call-launch",
		SourceMessageID: "message-launch",
		ParentWorkID:    parentID,
		OriginTurnID:    "turn-launch",
		Capabilities: streams.WorkloadCapabilities{
			Discovery: "events_only",
			Output:    "none",
		},
	}
	if _, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID); err != nil {
		t.Fatalf("record launch: %v", err)
	}

	settled := streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    "shell-1",
		RunID:     "shell-1",
		Kind:      streams.WorkloadKindShell,
		Title:     "gh pr checks 4821 --watch",
		State:     streams.RunStateUnknown,
	}
	committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, settled, taskID, sessionID)
	if err != nil {
		t.Fatalf("record settlement: %v", err)
	}

	stored, err := svc.GetBackgroundWorkload(ctx, sessionID, "shell-1")
	if err != nil || stored == nil {
		t.Fatalf("GetBackgroundWorkload: %v %v", stored, err)
	}
	if stored.SourceCallID != "call-launch" || stored.SourceMessageID != "message-launch" {
		t.Fatalf("launch source identity erased: %+v", stored)
	}
	if stored.ParentWorkID == nil || *stored.ParentWorkID != parentID {
		t.Fatalf("parent identity erased: %+v", stored.ParentWorkID)
	}
	if stored.OriginTurnID != "turn-launch" {
		t.Fatalf("origin turn erased: %q", stored.OriginTurnID)
	}
	if stored.Capabilities == "" {
		t.Fatal("capability declaration was erased by a capability-less update")
	}
	if committed.SourceCallID != "call-launch" || committed.OriginTurnID != "turn-launch" {
		t.Fatalf("published projection lost launch identity: %+v", committed)
	}
	if committed.Capabilities.Output != "none" {
		t.Fatalf("published projection lost the declaration: %+v", committed.Capabilities)
	}
}

// TestRecordBackgroundWorkKeepsProviderRunIdentity pins that only an explicit
// provider run ID creates a run. A normalized update without one must not
// invent a second run keyed by the workload ID.
func TestRecordBackgroundWorkKeepsProviderRunIdentity(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newBackgroundWorkSession(t)

	start := streams.WorkloadRunObservation{
		SessionID: sessionID,
		WorkID:    "item-1",
		RunID:     "process-1",
		Kind:      streams.WorkloadKindShell,
		Title:     "sleep 300",
		State:     streams.RunStateRunning,
	}
	if _, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, start, taskID, sessionID); err != nil {
		t.Fatalf("record native start: %v", err)
	}

	// A normalized command update carries no provider run identity of its own.
	update := start
	update.RunID = ""
	update.Title = "sleep 300"
	if _, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, update, taskID, sessionID); err != nil {
		t.Fatalf("record normalized update: %v", err)
	}

	workload, err := svc.GetBackgroundWorkload(ctx, sessionID, "item-1")
	if err != nil || workload == nil {
		t.Fatalf("GetBackgroundWorkload: %v %v", workload, err)
	}
	runs, err := repo.ListBackgroundRunsByWorkload(ctx, sessionID, "item-1")
	if err != nil {
		t.Fatalf("ListBackgroundRuns: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want exactly the native process run", len(runs))
	}
	if runs[0].ID != "process-1" {
		t.Fatalf("run ID = %q, want process-1", runs[0].ID)
	}
}

func newClaudeShellSession(t *testing.T) (*Service, context.Context, string, string, *sqliterepo.Repository) {
	t.Helper()
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	wsID, taskID, sessionID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Claude shell"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: wsID, Title: "Claude shell"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}))
	return svc, ctx, taskID, sessionID, repo
}

func claudeShellEntity(native, detail string) string {
	return strconv.Quote(native) + ":" + detail
}

func claudeShellCaps(output string, actions bool) streams.WorkloadCapabilities {
	caps := streams.WorkloadCapabilities{Discovery: "snapshot", Output: output, Transcript: true}
	if actions {
		caps.Actions = map[streams.WorkloadActionKind]streams.ActionCapability{
			streams.WorkloadActionStop: {Supported: true, Available: true},
		}
	}
	return caps
}

func claudeShellAliasObservation(
	sessionID, native, workID, callID, origin, title string,
	state streams.RunState,
) streams.WorkloadRunObservation {
	return streams.WorkloadRunObservation{
		SessionID:             sessionID,
		WorkID:                workID,
		Kind:                  streams.WorkloadKindShell,
		Title:                 title,
		State:                 state,
		OriginTurnID:          origin,
		SourceCallID:          callID,
		SourceAgentID:         claudeShellProviderID,
		SourceNativeSessionID: native,
		SourceVerified:        true,
	}
}

func seedClaudeShellLegacyPair(
	t *testing.T,
	repo *sqliterepo.Repository,
	taskID, sessionID, native, callID, shellID, origin, title string,
) {
	t.Helper()
	ctx := context.Background()
	startedAt := time.Now().UTC().Add(-time.Minute)
	finishedAt := time.Now().UTC()
	require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
		ID:           callID,
		TaskID:       taskID,
		SessionID:    sessionID,
		Kind:         string(streams.WorkloadKindShell),
		Title:        title,
		State:        string(streams.RunStateRunning),
		OriginTurnID: origin,
		SourceCallID: callID,
		Capabilities: streams.EncodeWorkloadCapabilities(claudeShellCaps("none", true)),
		StartedAt:    &startedAt,
		Revision:     1,
	}))
	require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
		ID:           shellID,
		TaskID:       taskID,
		SessionID:    sessionID,
		Kind:         string(streams.WorkloadKindShell),
		Title:        title,
		State:        string(streams.RunStateEnded),
		OriginTurnID: origin,
		SourceCallID: callID,
		Capabilities: streams.EncodeWorkloadCapabilities(claudeShellCaps("stream", false)),
		Output:       "retained job output",
		StartedAt:    &startedAt,
		FinishedAt:   &finishedAt,
		Revision:     1,
	}))
	require.NotEqual(t, callID, shellID)
	require.NotEmpty(t, native)
}

func assertSingleClaudeShellHistory(
	t *testing.T,
	workloads []*models.BackgroundWorkload,
	callID, origin string,
	wantActions bool,
) *models.BackgroundWorkload {
	t.Helper()
	require.Len(t, workloads, 1, "a reconciled Claude shell must expose one job")
	workload := workloads[0]
	require.Equal(t, callID, workload.ID)
	require.Equal(t, callID, workload.SourceCallID)
	require.Equal(t, origin, workload.OriginTurnID)
	require.Equal(t, string(streams.RunStateEnded), workload.State)
	require.Nil(t, workload.ExitCode, "unavailable exit evidence must stay unknown")
	require.Equal(t, "retained job output", workload.Output)
	caps, ok := streams.DecodeWorkloadCapabilities(workload.Capabilities)
	require.True(t, ok)
	require.Equal(t, "stream", caps.Output)
	require.Equal(t, wantActions, caps.Actions[streams.WorkloadActionStop].Supported)
	return workload
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeShellAliasRecovery(t *testing.T) {
	t.Run("both arrival orders converge on the launch identity", func(t *testing.T) {
		for _, order := range []string{"launch-first", "provider-first"} {
			t.Run(order, func(t *testing.T) {
				svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
				native := "native-" + order
				callID := claudeShellEntity(native, "call-1")
				shellID := claudeShellEntity(native, "shell:terminal-1")
				origin := "turn-1"
				launch := claudeShellAliasObservation(
					sessionID, native, callID, callID, origin, "Run tests", streams.RunStateRunning,
				)
				launch.Capabilities = claudeShellCaps("none", true)
				terminal := claudeShellAliasObservation(
					sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
				)
				terminal.Output = "retained job output"
				terminal.Capabilities = claudeShellCaps("stream", false)
				finishedAt := time.Now().UTC()
				terminal.FinishedAt = &finishedAt

				if order == "launch-first" {
					_, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
					require.NoError(t, err)
					require.True(t, changed)
				}
				committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, terminal, taskID, sessionID)
				require.NoError(t, err)
				require.True(t, changed)
				require.Equal(t, callID, committed.WorkID)
				require.Equal(t, streams.RunStateEnded, committed.State)
				if order == "provider-first" {
					committed, changed, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
					require.NoError(t, err)
					require.False(t, changed, "a delayed launch replay must not reopen or rewrite a terminal job")
					require.Equal(t, streams.RunStateEnded, committed.State)
				}
				workloads, err := svc.ListBackgroundWorkloads(ctx, sessionID)
				require.NoError(t, err)
				assertSingleClaudeShellHistory(t, workloads, callID, origin, order == "launch-first")
				providerRow, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
				require.NoError(t, err)
				require.Nil(t, providerRow)
			})
		}
	})

	t.Run("legacy pair reconciles on both sessions and preserves references", func(t *testing.T) {
		svc, ctx, _, _, repo := newClaudeShellSession(t)
		wsID := uuid.NewString()
		require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Second"}))
		firstTask := uuid.NewString()
		firstSession := uuid.NewString()
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: firstTask, WorkspaceID: wsID, Title: "First"}))
		require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: firstSession, TaskID: firstTask}))
		secondTask := uuid.NewString()
		secondSession := uuid.NewString()
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: secondTask, WorkspaceID: wsID, Title: "Second"}))
		require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: secondSession, TaskID: secondTask}))

		type sessionPair struct {
			taskID, sessionID, native, callID, shellID, origin string
		}
		pairs := []sessionPair{
			{taskID: firstTask, sessionID: firstSession, native: "native-legacy-1", origin: "turn-1"},
			{taskID: secondTask, sessionID: secondSession, native: "native-legacy-2", origin: "turn-2"},
		}
		for index := range pairs {
			pair := &pairs[index]
			pair.callID = claudeShellEntity(pair.native, "call-launch")
			pair.shellID = claudeShellEntity(pair.native, "shell:terminal-launch")
			seedClaudeShellLegacyPair(
				t, repo, pair.taskID, pair.sessionID, pair.native,
				pair.callID, pair.shellID, pair.origin, "Run tests",
			)
		}
		runID := "shell-run-1"
		require.NoError(t, repo.UpsertBackgroundRun(ctx, &models.BackgroundRun{
			ID: runID, WorkloadID: pairs[0].shellID, SessionID: pairs[0].sessionID,
			ProviderRunKey: pairs[0].callID, State: string(streams.RunStateEnded),
		}))
		require.NoError(t, repo.RecordBackgroundActionReceipt(ctx, &models.BackgroundActionReceipt{
			ID: uuid.NewString(), SessionID: pairs[0].sessionID, WorkloadID: pairs[0].shellID,
			RunID: runID, Action: string(streams.WorkloadActionStop), OperationID: "op-1", Status: "success",
		}))

		for _, pair := range pairs {
			workloads, err := svc.ListBackgroundWorkloads(ctx, pair.sessionID)
			require.NoError(t, err)
			assertSingleClaudeShellHistory(t, workloads, pair.callID, pair.origin, true)
			require.Greater(t, workloads[0].Revision, int64(1))
			source, err := repo.GetBackgroundWorkload(ctx, pair.sessionID, pair.shellID)
			require.NoError(t, err)
			require.Nil(t, source)
			again, err := svc.ListBackgroundWorkloads(ctx, pair.sessionID)
			require.NoError(t, err)
			require.Len(t, again, 1)
		}
		run, err := repo.GetBackgroundRun(ctx, pairs[0].sessionID, runID)
		require.NoError(t, err)
		require.Equal(t, pairs[0].callID, run.WorkloadID)
		receipt, err := repo.GetBackgroundActionReceipt(ctx, pairs[0].sessionID, "op-1")
		require.NoError(t, err)
		require.NotNil(t, receipt)
		require.Equal(t, pairs[0].callID, receipt.WorkloadID)

		// A delayed normalized launch replay must not reopen the reconciled
		// terminal row or restore the source identity.
		replay := claudeShellAliasObservation(
			pairs[0].sessionID, pairs[0].native, pairs[0].callID, pairs[0].callID,
			pairs[0].origin, "Run tests", streams.RunStateRunning,
		)
		replay.Capabilities = claudeShellCaps("none", true)
		committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, replay, pairs[0].taskID, pairs[0].sessionID,
		)
		require.NoError(t, err)
		require.False(t, changed)
		require.Equal(t, streams.RunStateEnded, committed.State)
	})

	t.Run("terminal fallback source rekeys when the launch call binds", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-fallback"
		callID := claudeShellEntity(native, "shell-launch")
		shellID := claudeShellEntity(native, "shell:terminal-1")
		fallbackSource := claudeShellEntity(native, "terminal:terminal-1")
		origin := "turn-1"
		initial := claudeShellAliasObservation(
			sessionID, native, shellID, fallbackSource, origin, "Run tests", streams.RunStateRunning,
		)
		initial.Capabilities = claudeShellCaps("snapshot", false)
		committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, initial, taskID, sessionID)
		require.NoError(t, err)
		require.Equal(t, shellID, committed.WorkID, "unbound terminal fallback must stay distinct")

		bound := claudeShellAliasObservation(
			sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		bound.Capabilities = claudeShellCaps("snapshot", false)
		bound.Output = "retained job output"
		finishedAt := time.Now().UTC()
		bound.FinishedAt = &finishedAt
		committed, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, bound, taskID, sessionID)
		require.NoError(t, err)
		require.Equal(t, callID, committed.WorkID)
		require.Equal(t, []string{shellID}, committed.ReplacedWorkIDs)
		require.Equal(t, streams.RunStateEnded, committed.State)
		workloads, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, workloads, 1)
		require.Equal(t, callID, workloads[0].ID)
		require.Nil(t, workloads[0].ExitCode)
		stale, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Nil(t, stale)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeShellAliasFences(t *testing.T) {
	t.Run("shared command and changed terminal do not settle a sibling run", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-fence-runs"
		callA := claudeShellEntity(native, "call-a")
		callB := claudeShellEntity(native, "call-b")
		origin := "turn-1"
		for _, callID := range []string{callA, callB} {
			launch := claudeShellAliasObservation(
				sessionID, native, callID, callID, origin, "go test ./...", streams.RunStateRunning,
			)
			launch.Capabilities = claudeShellCaps("none", true)
			_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
			require.NoError(t, err)
		}
		terminalB := claudeShellAliasObservation(
			sessionID, native, claudeShellEntity(native, "shell:terminal-b"), callB,
			origin, "go test ./...", streams.RunStateEnded,
		)
		terminalB.Output = "retained job output"
		terminalB.Capabilities = claudeShellCaps("stream", false)
		finishedAt := time.Now().UTC()
		terminalB.FinishedAt = &finishedAt
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, terminalB, taskID, sessionID)
		require.NoError(t, err)

		rowA, err := repo.GetBackgroundWorkload(ctx, sessionID, callA)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowA.State,
			"a terminal for a different launch call must not settle this run")
		rowB, err := repo.GetBackgroundWorkload(ctx, sessionID, callB)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateEnded), rowB.State)
		require.Nil(t, rowB.ExitCode)
		readback, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, readback, 2)
	})

	t.Run("missing bridge proof and another session stay distinct", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-fence-proof"
		callID := claudeShellEntity(native, "call-proof")
		shellID := claudeShellEntity(native, "shell:terminal-proof")
		origin := "turn-1"
		launch := claudeShellAliasObservation(
			sessionID, native, callID, callID, origin, "Run tests", streams.RunStateRunning,
		)
		launch.Capabilities = claudeShellCaps("none", true)
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
		require.NoError(t, err)

		unverified := claudeShellAliasObservation(
			sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		unverified.SourceVerified = false
		unverified.Output = "retained job output"
		unverified.Capabilities = claudeShellCaps("stream", false)
		finishedAt := time.Now().UTC()
		unverified.FinishedAt = &finishedAt
		committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, unverified, taskID, sessionID)
		require.NoError(t, err)
		require.Equal(t, shellID, committed.WorkID,
			"an observation without verified Claude evidence must keep its own identity")
		rowCall, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowCall.State)
		rowShell, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateEnded), rowShell.State)

		// Readback must not reconcile an unverified provider row into the
		// verified launch just because the persisted pair has matching fields.
		readback, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, readback, 2)
		rowCall, err = repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowCall.State)
		rowShell, err = repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateEnded), rowShell.State)

		// Another provider with the same shape keeps its own tracking.
		foreign := unverified
		foreign.SourceAgentID = "codex-acp"
		foreign.SourceVerified = true
		committed, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, foreign, taskID, sessionID)
		require.NoError(t, err)
		require.Equal(t, shellID, committed.WorkID)
		// Readback after a foreign observation still preserves both rows.
		readback, err = svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, readback, 2)
		rowCall, err = repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowCall.State)
		rowShell, err = repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateEnded), rowShell.State)

		// Another Kandev session cannot settle or merge the first session's job.
		otherTask, otherSession := uuid.NewString(), uuid.NewString()
		wsID := uuid.NewString()
		require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: wsID, Name: "Other"}))
		require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: otherTask, WorkspaceID: wsID, Title: "Other"}))
		require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: otherSession, TaskID: otherTask}))
		otherTerminal := claudeShellAliasObservation(
			otherSession, "native-other", claudeShellEntity("native-other", "shell:t"),
			claudeShellEntity("native-other", "call-c"), "turn-other", "Run tests", streams.RunStateEnded,
		)
		_, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, otherTerminal, otherTask, otherSession)
		require.NoError(t, err)
		rowCall, err = repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowCall.State)
	})

	t.Run("ambiguous origin and mismatched native scope stay separate", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-ambiguous"
		callID := claudeShellEntity(native, "call-launch")
		shellID := claudeShellEntity(native, "shell:terminal-1")
		origin := "turn-1"
		launch := claudeShellAliasObservation(
			sessionID, native, callID, callID, origin, "Run tests", streams.RunStateRunning,
		)
		launch.Capabilities = claudeShellCaps("none", true)
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
		require.NoError(t, err)

		replacedOwner := claudeShellAliasObservation(
			sessionID, native, shellID, callID, "turn-2", "Run tests", streams.RunStateEnded,
		)
		replacedOwner.Output = "retained job output"
		replacedOwner.Capabilities = claudeShellCaps("stream", false)
		finishedAt := time.Now().UTC()
		replacedOwner.FinishedAt = &finishedAt
		committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, replacedOwner, taskID, sessionID,
		)
		require.NoError(t, err)
		require.Equal(t, shellID, committed.WorkID,
			"a replaced owner turn must not settle the original launch")
		rowCall, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowCall.State)

		wrongNative := claudeShellAliasObservation(
			sessionID, "native-foreign", shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		wrongNative.Output = "retained job output"
		wrongNative.Capabilities = claudeShellCaps("stream", false)
		committed, _, err = svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, wrongNative, taskID, sessionID,
		)
		require.NoError(t, err)
		rowCall, err = repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowCall.State,
			"a mismatched native session scope must not resolve to the launch")
		require.NotEqual(t, callID, committed.WorkID)
		readback, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, readback, 2)
		rowCall, err = repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), rowCall.State)
	})
}
