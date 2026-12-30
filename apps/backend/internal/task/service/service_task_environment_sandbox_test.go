package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	spritesutil "github.com/kandev/kandev/internal/sprites"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

type sandboxDestroyCall struct {
	sandboxID   string
	executionID string
	metadata    map[string]interface{}
}

type metadataDestroyer struct {
	stubDestroyer
	calls       []sandboxDestroyCall
	metadataErr error
}

func (d *metadataDestroyer) DestroySandboxWithMetadata(
	_ context.Context,
	sandboxID, executionID string,
	metadata map[string]interface{},
) error {
	copied := make(map[string]interface{}, len(metadata))
	for key, value := range metadata {
		copied[key] = value
	}
	d.calls = append(d.calls, sandboxDestroyCall{
		sandboxID: sandboxID, executionID: executionID, metadata: copied,
	})
	return d.metadataErr
}

type stubExecutorDestroyRepo struct {
	repository.ExecutorRepository
	profile    *models.ExecutorProfile
	profileErr error
	rows       []*models.ExecutorRunning
	rowsErr    error
}

func (r *stubExecutorDestroyRepo) GetExecutorProfile(context.Context, string) (*models.ExecutorProfile, error) {
	return r.profile, r.profileErr
}

func (r *stubExecutorDestroyRepo) ListExecutorsRunningByTaskID(context.Context, string) ([]*models.ExecutorRunning, error) {
	return r.rows, r.rowsErr
}

func TestResetTaskEnvironmentPassesSpritesTokenSecretFromProfileAfterRestart(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-sprites", TaskID: "task-sprites", SandboxID: "sprite-1",
		ExecutorProfileID: "profile-sprites",
	}}
	destroyer := &metadataDestroyer{}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{
		ID: "profile-sprites",
		EnvVars: []models.ProfileEnvVar{{
			Key: "SPRITES_API_TOKEN", SecretID: "secret-sprite",
		}},
	}}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-sprites", ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment: %v", err)
	}
	if len(destroyer.calls) != 1 {
		t.Fatalf("sandbox destroy calls = %+v, want 1", destroyer.calls)
	}
	call := destroyer.calls[0]
	if call.sandboxID != "sprite-1" || call.executionID != "" {
		t.Fatalf("destroy target = %q execution %q", call.sandboxID, call.executionID)
	}
	if got := call.metadata["env_secret_id_SPRITES_API_TOKEN"]; got != "secret-sprite" {
		t.Fatalf("token secret metadata = %v, want secret-sprite", got)
	}
	if got := call.metadata[lifecycle.MetadataKeySpritesTokenProfileFallback]; got != true {
		t.Fatalf("profile fallback marker = %v, want true", got)
	}
	if _, ok := call.metadata["sprites_api_token"]; ok {
		t.Fatalf("literal token metadata unexpectedly set: %+v", call.metadata)
	}
	if !repo.deleted {
		t.Fatal("expected environment row to be deleted after destroy")
	}
}

func TestResetTaskEnvironmentUsesRunningRowExecutionAndSecretMetadata(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-sprites-row", TaskID: "task-sprites-row", SandboxID: "sprite-row",
		ExecutorProfileID: "profile-sprites",
	}}
	destroyer := &metadataDestroyer{}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{
		profile: &models.ExecutorProfile{ID: "profile-sprites", EnvVars: []models.ProfileEnvVar{{
			Key: "SPRITES_API_TOKEN", SecretID: "changed-profile-secret",
		}}},
		rows: []*models.ExecutorRunning{{
			AgentExecutionID: "exec-row",
			TaskID:           "task-sprites-row",
			Metadata: map[string]interface{}{
				"sprite_name":                     "sprite-row",
				"env_secret_id_SPRITES_API_TOKEN": "row-secret",
			},
		}},
	}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-sprites-row", ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment: %v", err)
	}
	if len(destroyer.calls) != 1 {
		t.Fatalf("sandbox destroy calls = %+v, want 1", destroyer.calls)
	}
	call := destroyer.calls[0]
	if call.executionID != "exec-row" {
		t.Fatalf("execution ID = %q, want exec-row", call.executionID)
	}
	if got := call.metadata["env_secret_id_SPRITES_API_TOKEN"]; got != "row-secret" {
		t.Fatalf("token secret metadata = %v, want row-secret", got)
	}
	if _, ok := call.metadata[lifecycle.MetadataKeySpritesTokenProfileFallback]; ok {
		t.Fatalf("running-row token was marked as a profile fallback: %+v", call.metadata)
	}
	if _, ok := call.metadata["cleanup_script"]; ok {
		t.Fatalf("cleanup script metadata leaked into destroy request: %+v", call.metadata)
	}
}

func TestResetTaskEnvironmentUsesEnvironmentSpritesTokenSecretWithoutRunningRow(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-sprites-resource", TaskID: "task-sprites-resource", SandboxID: "sprite-resource",
		ExecutorProfileID: "profile-sprites", SpritesTokenSecretID: "launch-secret",
	}}
	destroyer := &metadataDestroyer{}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{
		ID:      "profile-sprites",
		EnvVars: []models.ProfileEnvVar{{Key: "SPRITES_API_TOKEN", SecretID: "changed-profile-secret"}},
	}}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-sprites-resource", ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment: %v", err)
	}
	if len(destroyer.calls) != 1 {
		t.Fatalf("sandbox destroy calls = %+v, want 1", destroyer.calls)
	}
	metadata := destroyer.calls[0].metadata
	if got := metadata[lifecycle.MetadataKeySpritesTokenSecret]; got != "launch-secret" {
		t.Fatalf("token secret metadata = %v, want launch-secret", got)
	}
	if _, ok := metadata[lifecycle.MetadataKeySpritesTokenProfileFallback]; ok {
		t.Fatalf("environment token was marked as a profile fallback: %+v", metadata)
	}
}

func TestResetTaskEnvironmentKeepsRowOnProfileFallbackNotFoundWithoutRunningRow(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-sprites-profile-fallback", TaskID: "task-sprites-profile-fallback", SandboxID: "sprite-profile-fallback",
		ExecutorProfileID: "profile-sprites",
	}, resetJobID: "reset-job-sprites-profile-fallback"}
	destroyer := &metadataDestroyer{metadataErr: spritesutil.ErrSpriteNotFound}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{
		ID: "profile-sprites", EnvVars: []models.ProfileEnvVar{{Key: "SPRITES_API_TOKEN", Value: "current-profile-token"}},
	}}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	err := svc.ResetTaskEnvironment(context.Background(), "task-sprites-profile-fallback", ResetOptions{})
	if !errors.Is(err, spritesutil.ErrSpriteNotFound) {
		t.Fatalf("ResetTaskEnvironment error = %v, want ambiguous sprite not found", err)
	}
	if repo.deleted {
		t.Fatal("environment row deleted after profile-fallback not found")
	}
	if repo.resetReleased != models.TaskResourceCleanupStateFailed {
		t.Fatalf("reset state = %q, want failed", repo.resetReleased)
	}
	if len(destroyer.calls) != 1 {
		t.Fatalf("sandbox destroy calls = %+v, want 1", destroyer.calls)
	}
	metadata := destroyer.calls[0].metadata
	if metadata[lifecycle.MetadataKeySpritesTokenProfileFallback] != true {
		t.Fatalf("profile fallback marker = %v, want true", metadata[lifecycle.MetadataKeySpritesTokenProfileFallback])
	}
	if metadata[lifecycle.MetadataKeySpritesAPIToken] != "current-profile-token" {
		t.Fatalf("profile token metadata = %v", metadata[lifecycle.MetadataKeySpritesAPIToken])
	}
}

func TestResetTaskEnvironmentUsesLiteralProfileToken(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-sprites-literal", TaskID: "task-sprites-literal", SandboxID: "sprite-literal",
		ExecutorProfileID: "profile-sprites",
	}}
	destroyer := &metadataDestroyer{}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{
		ID:      "profile-sprites",
		EnvVars: []models.ProfileEnvVar{{Key: "SPRITES_API_TOKEN", Value: "literal-token"}},
	}}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-sprites-literal", ResetOptions{}); err != nil {
		t.Fatalf("ResetTaskEnvironment: %v", err)
	}
	if len(destroyer.calls) != 1 {
		t.Fatalf("sandbox destroy calls = %+v, want 1", destroyer.calls)
	}
	if got := destroyer.calls[0].metadata["sprites_api_token"]; got != "literal-token" {
		t.Fatalf("literal token metadata = %v, want literal-token", got)
	}
}

func TestResetTaskEnvironmentMissingSandboxTokenPreservesRow(t *testing.T) {
	repo := &stubEnvRepo{
		env: &models.TaskEnvironment{
			ID: "env-sprites-missing", TaskID: "task-sprites-missing", SandboxID: "sprite-missing",
			ExecutorProfileID: "profile-sprites",
		},
		resetJobID: "reset-job-sprites-missing",
	}
	destroyer := &metadataDestroyer{
		metadataErr: errors.New(`cannot destroy sprite "sprite-missing": no API token is available`),
	}
	svc := newResetTestService(t, repo)
	svc.executors = &stubExecutorDestroyRepo{profile: &models.ExecutorProfile{ID: "profile-sprites"}}
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)

	err := svc.ResetTaskEnvironment(context.Background(), "task-sprites-missing", ResetOptions{})
	if err == nil || !strings.Contains(err.Error(), "no API token") {
		t.Fatalf("ResetTaskEnvironment error = %v, want missing token error", err)
	}
	if repo.deleted {
		t.Fatal("environment row deleted despite sandbox destroy failure")
	}
	if repo.resetReleased != models.TaskResourceCleanupStateFailed {
		t.Fatalf("reset state = %q, want failed", repo.resetReleased)
	}
}

func TestDeleteTaskWithLifecycleCleanCheckDestroysSpritesSandboxWithProfileToken(t *testing.T) {
	ctx := context.Background()
	svc, _, repo := createTestService(t)
	svc.StopTaskResourceCleanupWorker()
	const (
		taskID    = "task-check-sprites"
		profileID = "profile-sprites-check"
		execID    = "exec-sprites-check"
		envID     = "env-check-sprites"
	)
	if err := repo.CreateExecutor(ctx, &models.Executor{
		ID: execID, Name: "Sprites", Type: models.ExecutorTypeSprites, Status: "active",
	}); err != nil {
		t.Fatalf("CreateExecutor: %v", err)
	}
	if err := repo.CreateExecutorProfile(ctx, &models.ExecutorProfile{
		ID: profileID, ExecutorID: execID, Name: "Sprites",
		EnvVars: []models.ProfileEnvVar{{Key: "SPRITES_API_TOKEN", SecretID: "secret-sprite"}},
	}); err != nil {
		t.Fatalf("CreateExecutorProfile: %v", err)
	}
	if err := repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-check-sprites", Name: "Workspace"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if err := repo.CreateWorkflow(ctx, &models.Workflow{ID: "wf-check-sprites", WorkspaceID: "ws-check-sprites", Name: "Workflow"}); err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	if err := repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: "ws-check-sprites", WorkflowID: "wf-check-sprites",
		WorkflowStepID: "step", Title: "Environment check: Sprites", Priority: "medium",
		Origin: models.TaskOriginEnvironmentCheck, IsEphemeral: true,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: envID, TaskID: taskID, ExecutorType: string(models.ExecutorTypeSprites),
		ExecutorProfileID: profileID, SandboxID: "sprite-check", Status: models.TaskEnvironmentStatusReady,
	}); err != nil {
		t.Fatalf("CreateTaskEnvironment: %v", err)
	}

	destroyer := &metadataDestroyer{}
	svc.SetEnvironmentDestroyer(destroyer)
	handoff := NewHandoffService(repo, repo, nil, nil, nil, nil)
	handoff.SetTaskResourceCleaner(svc)
	svc.SetTaskLifecycleCoordinator(handoff)

	if err := svc.DeleteTaskWithLifecycle(ctx, taskID); err != nil {
		t.Fatalf("DeleteTaskWithLifecycle: %v", err)
	}
	job := latestCleanupJob(t, repo, taskID, models.TaskResourceCleanupTriggerCascadeDelete)
	if err := svc.processTaskResourceCleanupJob(ctx, job.ID); err != nil {
		t.Fatalf("process cascade delete cleanup: %v", err)
	}
	if len(destroyer.calls) != 1 {
		t.Fatalf("sandbox destroy calls = %+v, want 1", destroyer.calls)
	}
	call := destroyer.calls[0]
	if call.sandboxID != "sprite-check" {
		t.Fatalf("sandbox ID = %q, want sprite-check", call.sandboxID)
	}
	if got := call.metadata["env_secret_id_SPRITES_API_TOKEN"]; got != "secret-sprite" {
		t.Fatalf("token secret metadata = %v, want secret-sprite", got)
	}
	if env, err := repo.GetTaskEnvironmentByTaskID(ctx, taskID); err != nil || env != nil {
		t.Fatalf("task environment after clean-check cleanup = %+v, %v; want nil", env, err)
	}
}
