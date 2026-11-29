package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

const (
	openCodeCandidateProfileID  = "candidate-opencode"
	openCodeFallbackProfileID   = "candidate-opencode-fallback"
	codexCandidateProfileID     = "candidate-codex"
	unknownAgentCandidateProfID = "candidate-unknown-agent"
)

type fakeCandidateAgents map[string]string

func (f fakeCandidateAgents) ProfileAgentID(_ context.Context, profileID string) (string, error) {
	if agent, ok := f[profileID]; ok {
		return agent, nil
	}
	return "", errors.New("profile not found")
}

func newModeOverrideTestService(t *testing.T, repo *sqliterepo.Repository, steps *mockStepGetter) *Service {
	t.Helper()
	svc := createTestService(repo, steps, newMockTaskRepo())
	svc.candidateAgents = fakeCandidateAgents{
		openCodeCandidateProfileID: "opencode-acp",
		openCodeFallbackProfileID:  "opencode-acp",
		codexCandidateProfileID:    "codex-acp",
	}
	return svc
}

// seedOpenCodeModeOverride records an OpenCode candidate session whose
// explicit runtime selection includes the OpenCode-only "build" mode.
func seedOpenCodeModeOverride(t *testing.T, repo *sqliterepo.Repository, sessionID string) {
	t.Helper()
	ctx := context.Background()
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.ExecutionProfileID = openCodeCandidateProfileID
	session.RouteGeneration = 1
	session.RouteState = "running"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	for key, value := range map[string]interface{}{
		models.SessionMetaKeyRuntimeConfig: models.SessionRuntimeConfig{Model: "opencode-model", Mode: "build"},
		models.SessionMetaKeySessionMode:   "build",
		models.SessionMetaKeyRuntimeConfigOverrides: models.SessionRuntimeConfig{
			Model: "opencode-model", Mode: "build", ConfigOptions: map[string]string{"effort": "high"},
		},
	} {
		if err := repo.SetSessionMetadataKey(ctx, sessionID, key, value); err != nil {
			t.Fatalf("seed %s: %v", key, err)
		}
	}
}

func switchCandidate(t *testing.T, svc *Service, sessionID, profileID string) *models.TaskSession {
	t.Helper()
	ctx := context.Background()
	if err := svc.persistDynamicLaunchDecision(ctx, sessionID, dynamicruntime.RouteDecision{
		ExecutionProfileID: profileID,
		Generation:         2,
	}); err != nil {
		t.Fatalf("persist candidate switch: %v", err)
	}
	session, err := svc.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("reload session: %v", err)
	}
	return session
}

func requireNoPersistedMode(t *testing.T, session *models.TaskSession) {
	t.Helper()
	if mode, ok := session.Metadata[models.SessionMetaKeySessionMode]; ok {
		t.Fatalf("session_mode = %#v, want none so the candidate profile mode applies", mode)
	}
	if effective, _ := models.LoadEffectiveSessionRuntimeConfig(session); effective.Mode != "" {
		t.Fatalf("effective runtime mode = %q, want none so the candidate profile mode applies", effective.Mode)
	}
}

func TestCandidateSwitchToDifferentAgentDropsModeOverride(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-agent-switch", "session-agent-switch", models.TaskSessionStateFailed)
	seedOpenCodeModeOverride(t, repo, "session-agent-switch")
	svc := newModeOverrideTestService(t, repo, newMockStepGetter())

	session := switchCandidate(t, svc, "session-agent-switch", codexCandidateProfileID)

	requireNoPersistedMode(t, session)
	overrides, _ := models.LoadSessionRuntimeConfigOverrides(session.Metadata)
	if overrides.Model != "opencode-model" || overrides.ConfigOptions["effort"] != "high" {
		t.Fatalf("non-mode overrides changed on agent switch: %#v", overrides)
	}
}

func TestCandidateSwitchToDifferentAgentKeepsWorkflowDeclaredMode(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSessionWithStep(t, repo, "task-agent-switch-step", "session-agent-switch-step", "step-plan")
	seedOpenCodeModeOverride(t, repo, "session-agent-switch-step")
	steps := newMockStepGetter()
	steps.steps["step-plan"] = &wfmodels.WorkflowStep{
		ID: "step-plan",
		Events: wfmodels.StepEvents{OnEnter: []wfmodels.OnEnterAction{{
			Type:   wfmodels.OnEnterSetSessionMode,
			Config: map[string]interface{}{"mode": "plan"},
		}}},
	}
	svc := newModeOverrideTestService(t, repo, steps)

	session := switchCandidate(t, svc, "session-agent-switch-step", codexCandidateProfileID)

	if mode := session.Metadata[models.SessionMetaKeySessionMode]; mode != "plan" {
		t.Fatalf("session_mode = %#v, want the workflow-declared mode %q", mode, "plan")
	}
	if overrides, _ := models.LoadSessionRuntimeConfigOverrides(session.Metadata); overrides.Mode != "" {
		t.Fatalf("previous agent mode override survived and would beat the workflow mode: %q", overrides.Mode)
	}
}

func TestCandidateSwitchWithinSameAgentKeepsModeOverride(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-same-agent", "session-same-agent", models.TaskSessionStateFailed)
	seedOpenCodeModeOverride(t, repo, "session-same-agent")
	svc := newModeOverrideTestService(t, repo, newMockStepGetter())

	session := switchCandidate(t, svc, "session-same-agent", openCodeFallbackProfileID)

	if overrides, _ := models.LoadSessionRuntimeConfigOverrides(session.Metadata); overrides.Mode != "build" {
		t.Fatalf("user mode override lost on a same-agent switch: %#v", overrides)
	}
}

func TestCandidateSwitchToUnknownAgentDropsModeOverride(t *testing.T) {
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-unknown-agent", "session-unknown-agent", models.TaskSessionStateFailed)
	seedOpenCodeModeOverride(t, repo, "session-unknown-agent")
	svc := newModeOverrideTestService(t, repo, newMockStepGetter())

	session := switchCandidate(t, svc, "session-unknown-agent", unknownAgentCandidateProfID)

	requireNoPersistedMode(t, session)
}

func TestCandidateSwitchDeletesEmptyOverridesAfterDroppingMode(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-mode-only", "session-mode-only", models.TaskSessionStateFailed)
	seedOpenCodeModeOverride(t, repo, "session-mode-only")
	if err := repo.SetSessionMetadataKey(ctx, "session-mode-only", models.SessionMetaKeyRuntimeConfigOverrides,
		models.SessionRuntimeConfig{Mode: "build"}); err != nil {
		t.Fatalf("seed mode-only override: %v", err)
	}
	svc := newModeOverrideTestService(t, repo, newMockStepGetter())

	session := switchCandidate(t, svc, "session-mode-only", codexCandidateProfileID)

	if raw, ok := session.Metadata[models.SessionMetaKeyRuntimeConfigOverrides]; ok {
		t.Fatalf("empty runtime_config_overrides kept after dropping its mode: %#v", raw)
	}
}

// A same-candidate retry after the candidate rejected the requested mode must
// not request that mode again.
func TestRejectedModeRetryDropsRejectedModeOverride(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, "task-rejected-mode", "session-rejected-mode", models.TaskSessionStateFailed)
	seedOpenCodeModeOverride(t, repo, "session-rejected-mode")
	session, err := repo.GetTaskSession(ctx, "session-rejected-mode")
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.ExecutionProfileID = codexCandidateProfileID
	session.RouteState = "starting"
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "running-rejected-mode", TaskID: "task-rejected-mode", SessionID: "session-rejected-mode",
		AgentExecutionID: "execution-rejected", Status: models.ExecutorRunningStatusPrepared,
	}); err != nil {
		t.Fatalf("seed executor running: %v", err)
	}
	promptNotSent := true
	if err := repo.SetSessionMetadataKey(ctx, "session-rejected-mode", models.SessionMetaKeyLastAgentError, models.LastAgentError{
		Message:     "The agent could not start.",
		OccurredAt:  time.Date(2026, time.November, 29, 11, 21, 52, 0, time.UTC),
		Phase:       models.LaunchErrorPhaseBootstrap,
		ExecutionID: "execution-rejected",
		Causes: []models.AgentErrorCause{{
			Operation:     models.AgentErrorCauseOperationResume,
			Code:          models.AgentErrorCauseCodePermissionModeFailed,
			Reason:        models.AgentErrorCauseReasonApplicationFailed,
			RequestedMode: "build",
			PromptNotSent: &promptNotSent,
		}},
	}); err != nil {
		t.Fatalf("seed last agent error: %v", err)
	}
	svc := newModeOverrideTestService(t, repo, newMockStepGetter())

	session = switchCandidate(t, svc, "session-rejected-mode", codexCandidateProfileID)

	requireNoPersistedMode(t, session)
	if rejected := session.Metadata[rejectedRuntimeSettingsExecution]; rejected != "execution-rejected" {
		t.Fatalf("rejected execution marker = %#v, want %q", rejected, "execution-rejected")
	}
}
