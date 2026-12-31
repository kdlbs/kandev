package service

import (
	"context"
	"fmt"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
	"testing"
	"time"
)

// AbandonOpenTurns iteration cap: with more than maxIterations open turns,
// the function still returns nil (caller swallows the error and the next
// completeTurnForSession sweep mops up the remainder).
func TestAbandonOpenTurns_IterationCap(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	const seeded = 20 // > maxIterations (16)
	for i := 0; i < seeded; i++ {
		turn := &models.Turn{
			ID:            fmt.Sprintf("turn-cap-%d", i),
			TaskSessionID: sessionID,
			TaskID:        "task-123",
			StartedAt:     time.Now().UTC(),
		}
		if err := repo.CreateTurn(ctx, turn); err != nil {
			t.Fatalf("seed turn %d: %v", i, err)
		}
	}

	if err := svc.AbandonOpenTurns(ctx, sessionID); err != nil {
		t.Fatalf("AbandonOpenTurns: %v", err)
	}

	// First sweep closes exactly maxIterations; remainder still open.
	turns, err := repo.ListTurnsBySession(ctx, sessionID)
	if err != nil {
		t.Fatalf("ListTurnsBySession: %v", err)
	}
	open := 0
	for _, turn := range turns {
		if turn.CompletedAt == nil {
			open++
		}
	}
	if open != seeded-16 {
		t.Fatalf("expected %d open turns after first sweep (cap=16), got %d", seeded-16, open)
	}

	// Second sweep finishes the job.
	if err := svc.AbandonOpenTurns(ctx, sessionID); err != nil {
		t.Fatalf("second AbandonOpenTurns: %v", err)
	}
	turns, _ = repo.ListTurnsBySession(ctx, sessionID)
	for _, turn := range turns {
		if turn.CompletedAt == nil {
			t.Fatalf("expected all turns closed after second sweep, %s still open", turn.ID)
		}
	}
}

func TestMergeExecutorConfigMetadataOnlyProjectsSharedConnectionAndOptions(t *testing.T) {
	info := &lifecycle.WorkspaceInfo{Metadata: map[string]interface{}{lifecycle.MetadataKeySSHShell: "zsh"}}
	mergeExecutorConfigMetadata(info, map[string]string{
		lifecycle.MetadataKeySSHConnectionID:      "shared-connection",
		lifecycle.MetadataKeySSHShell:             "bash",
		lifecycle.MetadataKeySSHHost:              "stale.example",
		lifecycle.MetadataKeySSHHostAlias:         "stale-alias",
		lifecycle.MetadataKeySSHRemoteAgentctlPID: "9999",
	})
	if len(info.Metadata) != 2 || info.Metadata[lifecycle.MetadataKeySSHConnectionID] != "shared-connection" ||
		info.Metadata[lifecycle.MetadataKeySSHShell] != "zsh" {
		t.Fatalf("unexpected fallback metadata: %v", info.Metadata)
	}
}

func TestGetWorkspaceInfoForSession_SSHConfigProjectedWhenNoRunningRecord(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()

	setupTestTask(t, repo)
	now := time.Now().UTC()

	const connectionID = "shared-connection"
	if err := repo.CreateExecutor(ctx, &models.Executor{
		ID:        "ssh-exec-1",
		Name:      "my-ssh-host",
		Type:      models.ExecutorTypeSSH,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatalf("failed to create ssh executor: %v", err)
	}
	if _, err := repo.DB().ExecContext(ctx, `UPDATE executors SET config=? WHERE id='ssh-exec-1'`, `{"ssh_connection_id":"`+connectionID+`"}`); err != nil {
		t.Fatal(err)
	}

	// Completed session pointing at the SSH executor, with NO ExecutorRunning record.
	session := &models.TaskSession{
		ID:                "session-ssh-1",
		TaskID:            "task-123",
		TaskEnvironmentID: "env-123",
		AgentProfileID:    "profile-1",
		ExecutorID:        "ssh-exec-1",
		State:             models.TaskSessionStateCompleted,
		StartedAt:         now,
		UpdatedAt:         now,
	}
	if err := repo.CreateTaskSession(ctx, session); err != nil {
		t.Fatalf("failed to create session: %v", err)
	}

	info, err := svc.GetWorkspaceInfoForSession(ctx, "task-123", "session-ssh-1")
	if err != nil {
		t.Fatalf("GetWorkspaceInfoForSession returned error: %v", err)
	}
	if info.ExecutorType != string(models.ExecutorTypeSSH) {
		t.Fatalf("ExecutorType = %q, want ssh", info.ExecutorType)
	}
	if got := info.Metadata[lifecycle.MetadataKeySSHConnectionID]; got != connectionID {
		t.Fatalf("connection = %v, want %q", got, connectionID)
	}
}

func TestBuildTurnRuntimeConfigSnapshotCapturesImmutableProvider(t *testing.T) {
	session := &models.TaskSession{
		AgentProfileSnapshot: map[string]interface{}{"agent_name": "claude-acp", "model": "old-model"},
		Metadata: map[string]interface{}{
			models.SessionMetaKeyRuntimeConfigOverrides: map[string]interface{}{"model": "sonnet"},
		},
	}
	first := buildTurnRuntimeConfigSnapshot(session)
	if first.Provider != "claude-acp" || first.Model != "sonnet" {
		t.Fatalf("first snapshot = %+v", first)
	}
	session.AgentProfileSnapshot["agent_name"] = "codex-acp"
	session.Metadata[models.SessionMetaKeyRuntimeConfigOverrides] = map[string]interface{}{"model": "gpt-5"}
	second := buildTurnRuntimeConfigSnapshot(session)
	if second.Provider != "codex-acp" || second.Model != "gpt-5" {
		t.Fatalf("second snapshot = %+v", second)
	}
	if first.Provider != "claude-acp" || first.Model != "sonnet" {
		t.Fatalf("earlier snapshot changed after route switch: %+v", first)
	}
}
